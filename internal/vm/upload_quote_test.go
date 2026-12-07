package vm

import (
	"context"
	"strings"
	"testing"
)

func TestRemoteShellPathQuotes(t *testing.T) {
	for path, wantPrefix := range map[string]string{
		"~/x":             `"$HOME"/`,
		"~/a'b; rm -rf ~": `"$HOME"/`,
		"/plain path/f":   `'`,
	} {
		q := remoteShellPath(path)
		if !strings.HasPrefix(q, wantPrefix) {
			t.Errorf("remoteShellPath(%q) = %q, want prefix %q", path, q, wantPrefix)
		}
	}
	// an injected separator must be inside the single quotes, not a command boundary
	if q := remoteShellPath("~/a'; touch pwned; echo 'x"); strings.Contains(q, "'; touch") && !strings.Contains(q, `'\''`) {
		t.Errorf("shell metacharacters not escaped in %q", q)
	}
	// end-to-end through the test SSH server: a path with a space and quote lands as one file
	_, s := setup(t)
	v, err := Dial(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.Upload("~/a b'c", 0o600, strings.NewReader("ok")); err != nil {
		t.Fatalf("Upload quoted path: %v", err)
	}
}
