package cli

import (
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/remote"
)

func TestNomadModes(t *testing.T) {
	t.Setenv("SORTIE_NOMAD_IP", "127.0.0.1")
	t.Setenv("SORTIE_NOMAD_IDLE", "2s")
	t.Setenv("NOMAD_SERVERS", "10.1.1.2:4647")
	for _, tc := range []struct {
		mode           string
		external, fail bool
	}{
		{"", false, false}, {"auto", false, false}, {"", true, false}, {"external", true, false}, {"external", false, true}, {"off", true, true}, {"off", false, true}, {"other", false, true},
	} {
		t.Setenv("SORTIE_NOMAD_MODE", tc.mode)
		l := launch{flags: runFlags{profile: remote.ProfileNomad}}
		if tc.external {
			l.flags.env = []string{"NOMAD_SERVERS"}
		}
		err := l.readProfile()
		if (err != nil) != tc.fail {
			t.Fatalf("%+v: %v", tc, err)
		}
		if err == nil {
			want := "127.0.0.1"
			if tc.external {
				want = "10.1.1.2"
			}
			if string(l.envFile) != "NOMAD_SERVERS="+want+":4647\n" || (l.nomadIP == "") != tc.external {
				t.Fatalf("%+v: %q, %s", tc, l.envFile, l.nomadIP)
			}
		}
	}
	t.Setenv("SORTIE_NOMAD_MODE", "auto")
	for _, v := range []string{"0.0.0.0", "8.8.8.8", "invalid"} {
		t.Setenv("SORTIE_NOMAD_IP", v)
		if _, err := nomadIP(""); err == nil {
			t.Fatalf("accepted %s", v)
		}
	}
	t.Setenv("SORTIE_NOMAD_IDLE", "0")
	if _, err := nomadIdle(); err == nil {
		t.Fatal("accepted zero timeout")
	}
	t.Setenv("SORTIE_NOMAD_MODE", "off")
	l := launch{flags: runFlags{profile: "paseo"}}
	if err := l.readProfile(); err != nil || strings.Contains(string(l.envFile), "NOMAD") {
		t.Fatalf("unrelated profile: %v", err)
	}
}
