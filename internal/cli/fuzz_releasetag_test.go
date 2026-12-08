package cli

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// validStoredVersion restates session's validVersion gate (unexported
// there): <=64 bytes, [A-Za-z0-9.+-_] only. refreshVersions persists
// releaseTag's result through Store.Save, so this is the pair boundary:
// a tag releaseTag accepts but this oracle rejects must fail Save, and
// one the oracle accepts must save cleanly.
func validStoredVersion(v string) bool {
	if len(v) > 64 {
		return false
	}
	for _, r := range v {
		if !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' ||
			r == '.' || r == '-' || r == '+' || r == '_') {
			return false
		}
	}
	return true
}

// FuzzReleaseTag fuzzes releaseTag over remote `--version` output: two
// lines ("gauntlet <v>", "microagent <v>") from a machine the operator
// may not control, whose result refreshVersions saves into the session
// file. Accepted output must be exactly two lines with line n reading
// "<name> <token>", the tag is "v"+token-minus-one-leading-v, and the
// tag must survive (or fail closed at) the Store.Save version gate —
// never reach the file in a form ls later prints unsanitized.
func FuzzReleaseTag(f *testing.F) {
	for _, s := range []string{
		"gauntlet 1.55.0\nmicroagent 2.0.1",
		"gauntlet v1.55.0\nmicroagent v2.0.1",
		"microagent 2.0.1\ngauntlet 1.55.0",
		"gauntlet 1.55.0\nmicroagent 2.0.1\n",
		"gauntlet ../../evil\nmicroagent 2.0.1",
		"gauntlet 1.0 extra\nmicroagent 2.0",
		"MOTD banner\ngauntlet 1.0\nmicroagent 2.0",
		"gauntlet\t1.0\r\nmicroagent 2.0",
		"gauntlet \nmicroagent 2.0",
		"",
		"gauntlet=1.0\nmicroagent 2.0",
		"gauntlet " + strings.Repeat("9", 70) + "\nmicroagent 2.0",
		"gauntlet vv1\nmicroagent v",
		"gauntlet ١.0\nmicroagent 2.0",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, out string) {
		if len(out) > 4096 || !utf8.ValidString(out) {
			return
		}
		lines := strings.Split(out, "\n")
		for _, tc := range []struct {
			n    int
			name string
		}{{0, "gauntlet"}, {1, "microagent"}} {
			tag, ok := releaseTag(out, tc.n, tc.name)
			// Independent oracle: exactly two lines, exactly two
			// fields on line n, first field the expected name.
			var wantTag string
			wantOK := len(lines) == 2
			if wantOK {
				flds := strings.Fields(lines[tc.n])
				if len(flds) != 2 || flds[0] != tc.name {
					wantOK = false
				} else {
					wantTag = "v" + strings.TrimPrefix(flds[1], "v")
				}
			}
			if ok != wantOK || tag != wantTag {
				t.Fatalf("releaseTag(%q, %d, %q) = %q, %v; want %q, %v",
					out, tc.n, tc.name, tag, ok, wantTag, wantOK)
			}
			if !ok {
				continue
			}
			// Pair assertion across the persistence boundary: Save
			// is the real gate, the oracle only predicts it.
			store := session.Store{Dir: t.TempDir()}
			s := &session.Session{ID: "20261207-150405", Backend: "ssh"}
			if tc.name == "gauntlet" {
				s.GauntletVersion = tag
			} else {
				s.MicroagentVersion = tag
			}
			err := store.Save(s)
			if validStoredVersion(tag) && err != nil {
				t.Fatalf("releaseTag(%q) = %q passes the version gate but Save rejects: %v", out, tag, err)
			}
			if !validStoredVersion(tag) && err == nil {
				t.Fatalf("releaseTag(%q) = %q fails the version gate but Save persisted it", out, tag)
			}
		}
	})
}
