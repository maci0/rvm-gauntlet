package backend

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

const (
	tailcatVersion = "0.8.0"
	tailcatSHA256  = "46a243659c28249f42702ecad4af136a388d5c8f7a77a7eaaa77f98495d5ba61"
	// ReleaseFile on a cloud VM tells its agent to end the turn; the run script creates it when gauntlet
	// exits, unless the session keeps the VM.
	ReleaseFile = "~/.rvm-release"
	// ConnectedFile on a cloud VM records that rvm-gauntlet reached it. Without it the agent ends its turn
	// orphanAfter past tailcat's start, so an abandoned launch (address lost, or rolled back) does not hold
	// a provider slot: closing the local CLI does not end a remote agy turn.
	ConnectedFile = "~/.rvm-connected"
	orphanAfter   = 20 * time.Minute
	// addressTimeout bounds boot, tailcat start and the address report (with its ntfy retries).
	addressTimeout = 10 * time.Minute
)

// cloudPrompt asks the agent to start a key-only tailcat SSH server, post its address to the ntfy topic
// (retrying: providers share egress IPs that ntfy rate-limits), and hold its turn until released. It is
// plain shell text: a base64-encoded command made Grok fail the run within seconds.
func cloudPrompt(ntfyBase, topic, pubkey string, waitS int) string {
	return fmt.Sprintf(`Worker VM setup for a remote gauntlet run. Do these steps with no commentary between them:
1. Run this shell block as written:
cd /tmp && curl -fsSL -m 60 -o tc.tgz https://github.com/tailscale/tailcat/releases/download/v%[1]s/tailcat_%[1]s_linux_amd64.tar.gz && echo "%[2]s  tc.tgz" | sha256sum -c - && tar -xzf tc.tgz tailcat && (setsid nohup ./tailcat serve --ssh-authorized-keys="%[3]s" ssh > /tmp/tc.log 2>&1 < /dev/null &) && for i in $(seq 30); do grep -q 'address:' /tmp/tc.log && break; sleep 1; done && for i in 1 2 3 4 5 6 7 8; do curl -fsS -m 20 -o /dev/null -d "tailcat=$(grep -o 'address: tc[A-Za-z0-9_-]*' /tmp/tc.log | cut -d' ' -f2)" %[4]s%[5]s && break; sleep $((RANDOM %% 30 + 15)); done
2. If step 1 failed, end your turn. Otherwise keep this turn open: run 'sleep %[6]d; if test -e %[7]s || { test ! -e %[8]s && test $(($(date +%%s) - $(stat -c %%Y /tmp/tc.log))) -gt %[9]d; }; then echo RELEASE; else echo ok; fi' in the foreground with the longest wait your tool allows. Each time it returns or times out, run it again immediately. If it prints RELEASE, end your turn. No commentary or reasoning between runs.
Do not edit repository files, commit, push, or open a PR.`,
		tailcatVersion, tailcatSHA256, keyOnly(pubkey), ntfyBase, topic, waitS, ReleaseFile, ConnectedFile,
		int(orphanAfter.Seconds()))
}

// keyOnly drops an authorized_keys comment ("user@host"): the provider needs no local user or host name.
func keyOnly(pubkey string) string {
	f := strings.Fields(pubkey)
	return strings.Join(f[:min(len(f), 2)], " ")
}

// provisionCloud is the Provision shared by cloud-agent backends: launch the agent with the prompt, then
// wait for the VM to report its tailcat address, failing early if the agent dies.
func provisionCloud(ctx context.Context, b Backend, s *session.Session, env Env, waitS int,
	launch func(ctx context.Context, s *session.Session, prompt string) error) error {
	topic := ntfy.NewTopic()
	if err := launch(ctx, s, cloudPrompt(env.Notify.Base, topic, env.PubKey, waitS)); err != nil {
		return err
	}
	fmt.Fprintf(env.Log, "agent %s started; waiting for its VM\n", s.Agent)
	alive := func() error {
		switch st := b.Status(ctx, s); st {
		case Refused:
			return fmt.Errorf("agent %s was refused: the provider's limit of running agents is reached (grok: 10, agy: 15); stop one first", s.Agent)
		case Failed, Stopped:
			return fmt.Errorf("agent %s is %s before its VM came up", s.Agent, st)
		}
		return nil
	}
	addr, err := env.Notify.WaitAddress(ctx, topic, addressTimeout, alive)
	if err != nil {
		return err
	}
	s.Transport, s.Addr, s.User = session.TransportTailcat, addr, ""
	return nil
}
