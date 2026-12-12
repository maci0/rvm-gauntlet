package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/vm"
)

func (a *App) control(ctx context.Context, s *session.Session, op string) error {
	if op == "resume" {
		b, err := backendFor(s)
		if err != nil {
			return err
		}
		r, ok := b.(resumer)
		if !ok {
			return errors.New("this backend cannot resume an agent")
		}
		_, err = r.Resume(ctx, s)
		return err
	}
	if !s.Runs() {
		return usageErrf("shell sessions have no workload")
	}
	if s.Gauntlet() && op != "stop" {
		return usageErrf("Gauntlet may have already pushed commits, use a new run")
	}
	if s.Profile == remote.ProfileNomad && s.NomadIP != "" && op != "stop" {
		ip, err := nomadIP("")
		if err != nil {
			return err
		}
		if s.NomadIP != ip {
			return errors.New("managed Nomad address changed; restore the original SORTIE_NOMAD_IP before restarting")
		}
		if err = a.ensureNomad(ctx, ip); err != nil {
			return err
		}
	}
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		return err
	}
	defer v.Close()
	d := qSessionDir(s)
	cmd := "cd " + d + " && command -v tmux >/dev/null && mkdir .control && (trap 'rmdir .control' EXIT; "
	if op == "start" {
		cmd += "if tmux has-session -t " + tmuxTarget(s) + " 2>/dev/null && [ ! -f exit-code ]; then echo 'workload still running' >&2; exit 1; fi; "
	}
	cmd += "{ " + stopRunCmd(s) + "; } || exit 1; "
	cmd += `if [ -s profile.pid ] && [ ! -e exit-code ]; then
 p=$(cat profile.pid); case "$p" in ""|*[!0-9]*) exit 1;; esac
 for i in 1 2 3 4 5; do kill -0 "$p" 2>/dev/null || break; sleep 1; done
 if kill -0 "$p" 2>/dev/null; then echo "profile still running" >&2; exit 1; fi
 fi; `
	if op != "stop" {
		if err := a.invalidateCollection(s); err != nil {
			return err
		}
		cmd += "test -x ./launch.sh && rm -f running exit-code profile.pid && bash ./launch.sh"
	} else {
		cmd += "if [ ! -f exit-code ]; then echo 143 > .control/stopped && mv .control/stopped exit-code; fi"
	}
	cmd += ")"
	if _, err = v.OutputCtx(ctx, cmd); err != nil {
		return fmt.Errorf("%s workload: %w", op, err)
	}
	a.record(s, op, nil)
	return nil
}

func (a *App) keepalive(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("keepalive", flag.ContinueOnError)
	every := fs.Duration("interval", 10*time.Minute, "poll interval")
	if help, err := a.parseFlagsErr(fs, args); help || err != nil {
		return err
	}
	if *every <= 0 || fs.NArg() == 0 {
		return usageErrf("keepalive needs a positive interval and at least one ID")
	}
	ids := []string{}
	for _, id := range fs.Args() {
		s, err := a.resolve(ctx, id)
		if err != nil {
			return err
		}
		if !canResume(s) {
			return usageErrf("session does not support keepalive")
		}
		ids = append(ids, s.ID)
	}
	for {
		for _, id := range ids {
			s, err := a.Store.Load(id)
			if err != nil {
				return err
			}
			if err = a.control(ctx, s, "resume"); err != nil {
				fmt.Fprintf(a.Err, "warning: %s: keepalive failed\n", id)
			}
		}
		if err := a.sleep(ctx, *every); err != nil {
			return err
		}
	}
}

func (a *App) finishRun(ctx context.Context, s *session.Session, f runFlags) error {
	wait := ctx
	expiry := f.ttl > 0 && (f.timeout == 0 || f.ttl <= f.timeout)
	if expiry {
		f.timeout = f.ttl
	}
	if f.timeout != 0 {
		var cancel context.CancelFunc
		wait, cancel = context.WithTimeout(ctx, f.timeout)
		defer cancel()
	}
	var forward chan error
	if f.publish != "" {
		var cancel context.CancelFunc
		wait, cancel = context.WithCancel(wait)
		forward = make(chan error, 1)
		go func() { forward <- a.port(wait, []string{s.ID, f.publish}); cancel() }()
		defer cancel()
	}
	err := a.waitSession(wait, s, 2*time.Second, false)
	if forward != nil && wait.Err() == context.Canceled && ctx.Err() == nil {
		return fmt.Errorf("port forwarding stopped, kept session %s: %w", s.ID, <-forward)
	}
	if errors.Is(wait.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		if stopErr := a.control(ctx, s, "stop"); stopErr != nil {
			return fmt.Errorf("timeout, failed to stop %s: %w", s.ID, stopErr)
		}
		if !expiry {
			return fmt.Errorf("session %s timed out, retained for recovery", s.ID)
		}
		err = exitCode(124)
	}
	var code exitCode
	if !errors.As(err, &code) {
		return err
	}
	if len(f.downloads) > 0 {
		v, err := vm.Dial(ctx, connOf(s))
		if err != nil {
			return err
		}
		defer v.Close()
		for _, t := range f.downloads {
			if err = copyPath(ctx, v, t, true, true); err != nil {
				return fmt.Errorf("download failed, kept session %s: %w", s.ID, err)
			}
		}
	}
	if f.autoRemove {
		b := &App{Out: a.Out, Err: a.Err, Store: a.Store, Now: a.Now}
		if err = b.remove(ctx, []string{s.ID}); err != nil {
			return err
		}
	}
	if a.json {
		if err = a.emit(map[string]any{"id": s.ID, "backend": s.Backend, "profile": s.ProfileName(), "exit_code": int(code)}); err != nil {
			return err
		}
	}
	return code
}

func (a *App) workFiles(ctx context.Context, op string, args []string) error {
	if op == "artifacts" {
		switch first(args) {
		case "pull":
			op = "export"
		case "ls":
		default:
			return usageErrf("expected artifacts ls ID or artifacts pull ID DEST")
		}
		args = args[1:]
	}
	if op == "export" {
		if len(args) != 2 || args[0] == "" {
			return usageErrf("export needs ID DEST")
		}
		s, err := a.resolve(ctx, args[0])
		if err != nil {
			return err
		}
		return a.cp(ctx, []string{"-r", s.ID + ":" + sessionDirPath(s) + "/artifacts", filepath.Clean(args[1])})
	}
	return a.withTarget(ctx, args, func(s *session.Session) error {
		var cmd string
		switch op {
		case "top":
			cmd = "ps -eo pid,user,pcpu,pmem,comm --sort=-pcpu"
		case "artifacts":
			cmd = "cd " + qSessionDir(s) + "/artifacts && find . -type f -print"
		case "diff":
			if !s.Gauntlet() || !isObjectID(s.Base) {
				return usageErrf("diff needs a Gauntlet checkout with a base revision")
			}
			cmd = "cd " + remote.Path(s.Workdir) + " && git --no-pager diff --no-ext-diff --no-textconv " + remote.Quote(s.Base) + " --"
		}
		return a.streamCmd(ctx, s, cmd)
	})
}

const sampleLinux = `set -e
cpu() { awk '/^cpu / {printf "%.0f %.0f\n",$2+$3+$4+$5+$6+$7+$8+$9,$5+$6;exit}' /proc/stat; }
before=$(cpu); sleep 1; after=$(cpu)
awk -v a="$before" -v b="$after" 'BEGIN{split(a,x);split(b,y);d=y[1]-x[1];if(d<=0)exit 1;printf "%.0f\n",100*(1-(y[2]-x[2])/d)}'
awk '/^MemTotal:/ {t=$2} /^MemAvailable:/ {a=$2;ok=1} END{if(!ok||!t)exit 1; printf "%.0f %.0f\n",t-a,t}' /proc/meminfo
df -Pk / | awk 'NR==2 {print $3,$2}'
awk 'NR>2 && $1!="lo:" {r+=$2;t+=$10}END{printf "%.0f %.0f\n",r,t}' /proc/net/dev`

func (a *App) stats(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	once := fs.Bool("no-stream", false, "one sample per session and exit")
	all := fs.Bool("all", false, "sample all saved sessions")
	if help, err := a.parseFlagsErr(fs, args); help || err != nil {
		return err
	}
	if !*all {
		return a.withTarget(ctx, fs.Args(), func(s *session.Session) error {
			v, err := vm.Dial(ctx, connOf(s))
			if err != nil {
				return err
			}
			defer v.Close()
			for {
				raw, err := v.OutputCtx(ctx, sampleLinux)
				if err != nil {
					return err
				}
				sampleErr, writeErr := a.writeSample(s.ID, raw)
				if err = errors.Join(sampleErr, writeErr); err != nil || *once {
					return err
				}
				if err = a.sleep(ctx, time.Second); err != nil {
					return err
				}
			}
		})
	}
	if fs.NArg() != 0 {
		return usageErrf("stats --all cannot take an ID")
	}
	for {
		sessions, err := a.Store.List()
		if err != nil || len(sessions) == 0 {
			return err
		}
		failed, err := a.statsRound(ctx, sessions)
		if err != nil {
			return err
		}
		if *once {
			if failed {
				return errors.New("stats unavailable for one or more sessions")
			}
			return nil
		}
		if err = a.sleep(ctx, time.Second); err != nil {
			return err
		}
	}
}

func (a *App) statsRound(ctx context.Context, sessions []*session.Session) (failed bool, err error) {
	type result struct {
		id, raw string
		err     error
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan *session.Session)
	results := make(chan result)
	var wg sync.WaitGroup
	for range min(listProbes, len(sessions)) {
		wg.Go(func() {
			for s := range jobs {
				pctx, stop := context.WithTimeout(ctx, versionProbeTimeout)
				v, err := vm.Probe(pctx, connOf(s))
				var raw string
				if err == nil {
					raw, err = v.OutputCtx(pctx, sampleLinux)
					v.Close()
				}
				stop()
				select {
				case results <- result{s.ID, raw, err}:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() {
		defer func() {
			close(jobs)
			wg.Wait()
			close(results)
		}()
		for _, s := range sessions {
			select {
			case jobs <- s:
			case <-ctx.Done():
				return
			}
		}
	}()
	for r := range results {
		if ctx.Err() != nil || err != nil {
			continue
		}
		if r.err == nil {
			r.err, err = a.writeSample(r.id, r.raw)
			if err != nil {
				cancel()
			}
		}
		if r.err != nil {
			fmt.Fprintf(a.Err, "warning: %s: stats unavailable\n", r.id)
			failed = true
		}
	}
	if err != nil {
		return failed, err
	}
	return failed, ctx.Err()
}

var statKeys = [...]string{"cpu_percent", "memory_used_kib", "memory_total_kib", "disk_used_kib", "disk_total_kib", "rx_bytes", "tx_bytes"}

func (a *App) writeSample(id, raw string) (sampleErr, writeErr error) {
	fields := strings.Fields(raw)
	if len(fields) != len(statKeys) {
		return errors.New("missing Linux metrics"), nil
	}
	sample := map[string]any{"id": id}
	for i, x := range fields {
		n, err := strconv.ParseUint(x, 10, 64)
		if err != nil || i == 0 && n > 100 {
			return errors.New("invalid Linux reading"), nil
		}
		sample[statKeys[i]] = n
	}
	if a.json {
		return nil, a.emit(sample)
	}
	_, err := fmt.Fprintf(a.Out, "%s  CPU %s%%  RAM %s/%s KiB  disk %s/%s KiB  RX/TX %s/%s B\n", id, fields[0], fields[1], fields[2], fields[3], fields[4], fields[5], fields[6])
	return nil, err
}
