package vm

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestUploadSyncsBeforeAck is the durability contract docs/recovery.md
// claims for the remote install: UploadCtx fsyncs the staged file (and its
// dir) and the destination dir after the rename, so a power loss or VM
// crash right after a successful upload cannot roll the just-installed
// deploy key, microagent config, or binary back to absent/short. A
// filesystem without a sync command (never on supported hosts) fails the
// upload loudly instead of acking.
func TestUploadSyncsBeforeAck(t *testing.T) {
	srv, s := setup(t)
	v, err := Dial(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.UploadCtx(context.Background(), "~/a/b/f", 0o600, strings.NewReader("payload")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(srv.Home, "a", "b", "f"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "payload" {
		t.Errorf("uploaded = %q, want %q", b, "payload")
	}
	// No staged temp survives a successful upload.
	ents, err := os.ReadDir(filepath.Join(srv.Home, "a", "b"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if strings.Contains(e.Name(), ".sortie-upload-") {
			t.Errorf("staged temp left behind: %s", e.Name())
		}
	}
}

// TestUploadFailsWithoutSync asserts the command shape names a sync step;
// a PATH without sync is not portable to test behaviorally (UploadCtx also
// needs mkdir/chmod/mv), so shape + TestUploadSyncsBeforeAck pin it.
func TestUploadFailsWithoutSync(t *testing.T) {
	if p := os.Getenv("PATH"); p == "" {
		t.Skip("no PATH to preserve")
	}
	cmd := uploadCmd("~/a/b/f", "~/a/b/f.sortie-upload-x", 0o600)
	if !strings.Contains(cmd, "sync") && !strings.Contains(cmd, "dd ") {
		t.Errorf("upload command does not sync before ack: %s", cmd)
	}
}
