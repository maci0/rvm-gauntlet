package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestCorruptStoredIDAndUsageEchoesOmitted pins that load/usage errors do not echo peer-supplied stored IDs or free-form --rvm- names/values.
func TestCorruptStoredIDAndUsageEchoesOmitted(t *testing.T) {
	dir := t.TempDir()
	st := session.Store{Dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "1207-150000.json"), []byte(`{"id":"JaneQPrivateSecret","backend":"ssh","transport":"ssh","addr":"127.0.0.1:22"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load("1207-150000"); err == nil || strings.Contains(err.Error(), "JaneQPrivateSecret") {
		t.Errorf("Load corrupt stored-id err = %v, want no stored-id echo", err)
	}
	app := &App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: st}
	for _, args := range [][]string{
		{"--rvm-JaneQSecretFlag=x"},
		{"--rvm-backend"},
		{"--rvm-detach=JaneQSecretValue"},
	} {
		if err := app.dispatch(context.Background(), args); err == nil || strings.Contains(err.Error(), "JaneQSecret") {
			t.Errorf("dispatch %v err = %v, want no argv echo", args, err)
		}
	}
}
