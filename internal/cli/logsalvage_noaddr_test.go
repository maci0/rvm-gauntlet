package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRemoveForceNoAddressCloudRecordsEvidence pins the zero-address
// cloud drop: agent launched (Agent set, persisted before the address
// wait) but no address ever arrived, so rm --force cannot inspect
// the checkout. Evidence must be recorded before Release; if
// Release then fails closed the session survives for retry.
func TestRemoveForceNoAddressCloudRecordsEvidence(t *testing.T) {
	f := newFixture(t)
	f.s.Backend = "grok"
	f.s.Workdir = "/workspace"
	f.s.Transport = "tailcat"
	f.s.Agent = "agent-1"
	f.s.Addr = ""
	if err := f.app.Store.Save(f.s); err != nil {
		t.Fatal(err)
	}
	if err := f.run("rm", f.s.ID); err == nil || !strings.Contains(err.Error(), "no recorded address") || !f.app.Store.Exists(f.s.ID) {
		t.Fatalf("plain rm without an address = %v; want refusal and a saved session", err)
	}
	err := f.run("rm", "--force", f.s.ID)
	if err == nil && f.app.Store.Exists(f.s.ID) {
		t.Error("rm --force no-address kept the session after success")
	}
	if err != nil && !f.app.Store.Exists(f.s.ID) {
		t.Errorf("rm --force no-address failed (%v) yet forgot the session", err)
	}
	b, rerr := os.ReadFile(filepath.Join(f.app.Store.Dir, "logs", f.s.ID+".dropped"))
	if rerr != nil {
		t.Fatalf("dropped-work evidence: %v (rm err: %v)", rerr, err)
	}
	if !strings.Contains(string(b), "unreachable") || !strings.Contains(string(b), "no address") {
		t.Errorf("evidence = %q, want an unreachable no-address note", b)
	}
}
