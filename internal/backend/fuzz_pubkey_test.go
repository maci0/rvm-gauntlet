package backend

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzValidPubKey fuzzes validPubkey, the prompt-safety gate for the
// authorized_keys line doctor reads from the sibling .pub. Its accepted
// type+blob is embedded verbatim inside a double-quoted shell argument in
// the cloud prompt (cloudPrompt), so any accepted value must be free of
// every character that could break that quoting or split the line, and
// must re-validate identically (round-trip): a missed metacharacter is
// shell injection into the agent's prompt, and a value that validates
// once but not again would strand a launch between prepare and prompt.
func FuzzValidPubKey(f *testing.F) {
	blob := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef-structurally-valid-blob"))
	for _, s := range []string{
		"ssh-ed25519 " + blob + " me@host",
		"ssh-ed25519 " + blob,
		"ssh-rsa " + blob + " comment with spaces",
		"\ufeffssh-ed25519 " + blob + " me@host",
		"ecdsa-sha2-nistp256 " + blob,
		"sk-ssh-ed25519@openssh.com " + blob,
		"ssh-ed25519 AAAA\"; touch pwned",
		"ssh-ed25519 " + blob + " $(touch pwned)",
		"ssh-ed25519 " + blob + "\nmalicious second line",
		"ssh-ed25519 `touch pwned`",
		"ssh-ed25519 " + blob + "; touch pwned",
		"ssh-dss " + blob,
		"ssh-ed25519 AAAA",
		"ssh-ed25519 " + blob + " extra fields here",
		"  ssh-ed25519 " + blob + "  ",
		"ssh-ed25519\t" + blob,
		"ssh-ed25519 " + blob + " comment\xffbad-utf8",
		"ssh-ed25519 " + strings.Repeat("A", 15) + "=",
		"",
		"not-a-key",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		if len(in) > 8192 {
			return
		}
		got, err := validPubkey(in)
		if err != nil {
			return
		}
		if !utf8.ValidString(got) {
			t.Fatalf("validPubkey(%q) accepted invalid UTF-8 %q", in, got)
		}
		if strings.ContainsAny(got, "\r\n\"$`\\;|&<>(){}[]!#*?~ \t") && !strings.Contains(got, " ") {
			t.Fatalf("validPubkey(%q) accepted shell-unsafe %q", in, got)
		}
		// Exactly one space separates type and blob; nothing else may ride
		// along (no comment, no metacharacter, no second key line).
		fields := strings.Fields(got)
		if len(fields) != 2 {
			t.Fatalf("validPubkey(%q) = %q, want exactly type+blob", in, got)
		}
		if got != fields[0]+" "+fields[1] {
			t.Fatalf("validPubkey(%q) = %q, want fields joined by one space", in, got)
		}
		for _, r := range got {
			if r < 0x20 || r == 0x7f {
				t.Fatalf("validPubkey(%q) = %q kept control %U", in, got, r)
			}
			if strings.ContainsRune("\"$`\\;|&<>(){}[]!#*?~\r\n", r) {
				t.Fatalf("validPubkey(%q) = %q kept shell metachar %q", in, got, r)
			}
		}
		switch fields[0] {
		case "ssh-ed25519", "ssh-rsa", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521", "sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com":
		default:
			t.Fatalf("validPubkey(%q) accepted unsupported type %q", in, fields[0])
		}
		decoded, derr := base64.StdEncoding.DecodeString(fields[1])
		if derr != nil || len(decoded) < 16 {
			t.Fatalf("validPubkey(%q) accepted blob that does not decode to >=16 bytes: %q (%v)", in, fields[1], derr)
		}
		// The blob must consist solely of base64 alphabet + padding:
		// DecodeString alone tolerates discarded non-zero trailing bits
		// (e.g. "...01="), which are inert here — the accepted text is
		// embedded verbatim, never re-decoded — so only the charset is
		// asserted, not canonical trailing bits.
		for _, r := range fields[1] {
			if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '/' || r == '=') {
				t.Fatalf("validPubkey(%q) accepted non-base64 char %q in blob %q", in, r, fields[1])
			}
		}
		// Round-trip: the accepted line re-validates to itself.
		again, err := validPubkey(got)
		if err != nil || again != got {
			t.Fatalf("validPubkey round-trip: validPubkey(%q) = %q, %v; want %q (from %q)", got, again, err, got, in)
		}
		// Cross the trust boundary validPubkey exists for: the value
		// cloudPrompt embeds in a double-quoted shell argument must not
		// be able to terminate that quoting or expand inside it.
		prompt, err := cloudPrompt("https://ntfy.sh/", "sortie-fuzz", in, 1, "", false)
		if err != nil {
			t.Fatalf("validPubkey accepted %q but cloudPrompt rejected it: %v", in, err)
		}
		if !strings.Contains(prompt, `--ssh-authorized-keys="`+got+`"`) {
			t.Fatalf("cloudPrompt(%q) does not embed accepted key verbatim", in)
		}
	})
}
