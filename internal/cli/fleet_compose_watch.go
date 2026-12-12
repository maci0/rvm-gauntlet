package cli

import (
	"context"
	"flag"
	"fmt"
	"path"
	"time"

	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

func (a *App) composeWatch(ctx context.Context, file string, args []string) error {
	fs := flag.NewFlagSet("compose watch", flag.ContinueOnError)
	interval := fs.Duration("interval", 2*time.Second, "time between sync passes")
	once := fs.Bool("once", false, "run one sync pass and exit")
	a.setUsage(fs, "sortie compose [--file PATH | --template NAME] watch [OPTIONS] SERVICE LOCAL REMOTE", "Sync changed files to existing replicas over SSH.")
	if help, err := a.parseFlagsErr(fs, args); help || err != nil {
		return err
	}
	name, local, dst := fs.Arg(0), fs.Arg(1), fs.Arg(2)
	if fs.NArg() != 3 || !session.ValidName(name) || local == "" || !validSyncPath(dst) || *interval <= 0 {
		return usageErrf("watch expects SERVICE LOCAL REMOTE, a valid remote subpath and a positive --interval")
	}
	cfg, err := readCompose(file)
	if err != nil {
		return err
	}
	if _, ok := cfg.Services[name]; !ok {
		return usageErrf("unknown Compose service")
	}
	for {
		targets, err := a.composeWatchTargets(cfg, name)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			return usageErrf("no active sessions for Compose service %s", name)
		}
		results := make([]outcome, 0, len(targets))
		for _, s := range targets {
			r := outcome{Target: s.Name, ID: s.ID}
			n, err := syncWatchSession(ctx, s, local, path.Clean(dst))
			if err != nil {
				r.Code = 1
				r.Output = textbound.SingleLine(textbound.RedactHome(err.Error()))
			} else if *once || n > 0 {
				r.Output = fmt.Sprintf("uploaded %d files", n)
			}
			if r.Output != "" {
				results = append(results, r)
			}
		}
		if len(results) > 0 {
			if err := a.fleetResults(ctx, results); err != nil {
				return err
			}
		}
		if *once {
			return ctx.Err()
		}
		if err := a.sleep(ctx, *interval); err != nil {
			return err
		}
	}
}

func (a *App) composeWatchTargets(cfg composeSpec, name string) ([]*session.Session, error) {
	st, err := a.readFleetState(cfg)
	if err != nil {
		return nil, err
	}
	jobs, err := cfg.jobs(st)
	if err != nil {
		return nil, err
	}
	all, err := a.Store.List()
	if err != nil {
		return nil, err
	}
	current := st.current(all)
	var targets []*session.Session
	for _, j := range jobs {
		if j.service != name || !cfg.active(st, j) || st.Retire[j.run.name] != "" {
			continue
		}
		head, ambiguous := reconcileHead(j, current)
		if ambiguous {
			return nil, fmt.Errorf("%s: conflicting worker records", j.run.name)
		}
		if head != nil && head.Addr != "" {
			targets = append(targets, head)
		}
	}
	return targets, nil
}

func syncWatchSession(ctx context.Context, s *session.Session, local, dst string) (int, error) {
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		return 0, err
	}
	defer v.Close()
	return syncTree(ctx, v, local, dst)
}
