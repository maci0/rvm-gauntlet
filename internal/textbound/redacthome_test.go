package textbound

import (
	"strings"
	"testing"
)

func TestRedactHomeCollapsesHome(t *testing.T) {
	home := t.TempDir()
	// TempDir lives under the real $HOME on most hosts, but set an explicit
	// fake home subtree by using HOME env: RedactHome reads os.UserHomeDir.
	t.Setenv("HOME", home)
	s := "fatal: cannot change to '" + home + "/janeq-private': No such"
	got := RedactHome(s)
	if strings.Contains(got, home) {
		t.Errorf("RedactHome kept $HOME: %q", got)
	}
	if !strings.Contains(got, "~/janeq-private") {
		t.Errorf("RedactHome = %q, want ~/janeq-private", got)
	}
	// Non-home text untouched.
	if got := RedactHome("/opt/other/repo"); got != "/opt/other/repo" {
		t.Errorf("RedactHome altered non-home path: %q", got)
	}
}
