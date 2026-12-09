package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/retry"
	"github.com/maci0/sortie/internal/vm"
)

// TestRemoveDoesNotTruncateSavedLogOnEmptyMachineLog: a rerun whose machine
// log is now empty (session dir partly wiped, or run.log truncated)
// must not erase the only surviving saved log, and plain rm must refuse.
func TestRemoveDoesNotTruncateSavedLogOnEmptyMachineLog(t *testing.T) {
	f := newFixture(t)
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if err := f.run("rm", f.s.ID); err != nil {
		t.Fatalf("first rm: %v", err)
	}
	// Session dir present again but its log empty, session file survived.
	if err := f.app.Store.Save(f.s); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.remoteD, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.remoteD, "run.log"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(f.app.Store.Dir, "logs", f.s.ID+".log")
	if err := f.run("rm", f.s.ID); err == nil {
		t.Fatalf("plain rm with empty machine log = nil, want refusal keeping the saved log")
	}
	if b, _ := os.ReadFile(logPath); string(b) != "review log\n" {
		t.Fatalf("saved log erased by empty-rerun rm: %q", b)
	}
	if !f.app.Store.Exists(f.s.ID) {
		t.Fatal("refused rm forgot the session")
	}
}

// TestRemoveForceUnreachableRecordsEvidence: rm --force on an unreachable
// ssh server forgets the session without any machine-side check; durable
// evidence of that unverified destruction must survive the session file.
func TestRemoveForceUnreachableRecordsEvidence(t *testing.T) {
	f := newFixture(t)
	oldDial := vm.DialRetry
	vm.DialRetry = retry.Policy{Attempts: 1, Base: time.Millisecond, Max: time.Millisecond}
	defer func() { vm.DialRetry = oldDial }()
	f.s.Addr = "127.0.0.1:1"
	if err := f.app.Store.Save(f.s); err != nil {
		t.Fatal(err)
	}
	if err := f.run("rm", "--force", f.s.ID); err != nil {
		t.Fatalf("rm --force unreachable: %v", err)
	}
	if f.app.Store.Exists(f.s.ID) {
		t.Error("rm --force kept the session")
	}
	b, err := os.ReadFile(filepath.Join(f.app.Store.Dir, "logs", f.s.ID+".dropped"))
	if err != nil {
		t.Fatalf("dropped-work evidence: %v", err)
	}
	if !strings.Contains(string(b), "unreachable") {
		t.Errorf("evidence = %q, want an unreachable note", b)
	}
	fi, err := os.Stat(filepath.Join(f.app.Store.Dir, "logs"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("logs dir mode = %o, want 700 (evidence must not sit in a wider dir)", fi.Mode().Perm())
	}
}

// TestRemoveForceUncheckedRecordsEvidence: when the unpushed-work check
// itself fails (checkout not a repo), rm --force still wipes but records
// durable evidence instead of nothing.
func TestRemoveForceUncheckedRecordsEvidence(t *testing.T) {
	f := newFixture(t)
	repo := filepath.Join(f.remoteD, "repo")
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repo, []byte("not a repo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.run("rm", "--force", f.s.ID); err != nil {
		t.Fatalf("rm --force unchecked: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(f.app.Store.Dir, "logs", f.s.ID+".dropped"))
	if err != nil {
		t.Fatalf("dropped-work evidence: %v", err)
	}
	if !strings.Contains(string(b), "unchecked") {
		t.Errorf("evidence = %q, want an unchecked note", b)
	}
	if _, err := os.Stat(f.remoteD); err == nil {
		t.Error("rm --force left the session directory on the server")
	}
}

// TestRemoveForceUnreachableCloudRecordsEvidence: rm --force on an
// unreachable cloud session archives the agent without ever inspecting
// the checkout; durable evidence of that unverified drop must survive
// the session file, exactly as for an unreachable ssh server.
func TestRemoveForceUnreachableCloudRecordsEvidence(t *testing.T) {
	f := newFixture(t)
	f.s.Backend = "grok"
	f.s.Workdir = "/workspace"
	f.s.Transport = "tailcat"
	f.s.Agent = ""
	f.s.Addr = "tc12345678901234567890"
	if err := f.app.Store.Save(f.s); err != nil {
		t.Fatal(err)
	}
	if err := f.run("rm", "--force", f.s.ID); err != nil {
		t.Fatalf("rm --force unreachable cloud: %v", err)
	}
	if f.app.Store.Exists(f.s.ID) {
		t.Error("rm --force kept the session")
	}
	b, err := os.ReadFile(filepath.Join(f.app.Store.Dir, "logs", f.s.ID+".dropped"))
	if err != nil {
		t.Fatalf("dropped-work evidence: %v", err)
	}
	if !strings.Contains(string(b), "unreachable") {
		t.Errorf("evidence = %q, want an unreachable note", b)
	}
}

// TestRemoveUnreachableCloudRefuses: plain rm must not release a cloud
// VM whose checkout it could not inspect, whether the dial failed or no
// address was ever recorded; --force is the only way to drop it unchecked.
func TestRemoveUnreachableCloudRefuses(t *testing.T) {
	for _, tc := range []struct{ name, agent, addr string }{
		{"dial fails", "", "tc12345678901234567890"},
		{"no address", "agent-1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.s.Backend = "grok"
			f.s.Workdir = "/workspace"
			f.s.Transport = "tailcat"
			f.s.Agent = tc.agent
			f.s.Addr = tc.addr
			if err := f.app.Store.Save(f.s); err != nil {
				t.Fatal(err)
			}
			if err := f.run("rm", f.s.ID); err == nil || !strings.Contains(err.Error(), "--force") {
				t.Errorf("plain rm = %v, want a refusal naming --force", err)
			}
			if !f.app.Store.Exists(f.s.ID) {
				t.Error("refused rm forgot the session")
			}
		})
	}
}
