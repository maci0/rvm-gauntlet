package vm

import "testing"

func TestSSHLoginName(t *testing.T) {
	for in, want := range map[string]string{
		"alice":                "alice",
		`WORKGROUP\Alice`:      "Alice",
		`DOMAIN\MACHINE\alice`: "alice",
		``:                     "",
		`\alice`:               "alice",
		`alice\`:               "",
	} {
		if got := sshLoginName(in); got != want {
			t.Errorf("sshLoginName(%q) = %q, want %q", in, got, want)
		}
	}
}
