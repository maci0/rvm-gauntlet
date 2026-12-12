package backend

import (
	"encoding/base64"
	"github.com/maci0/sortie/internal/ntfy"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzValidPubKey fuzzes validPubkey, the prompt-safety gate for the
// authorized_keys line doctor reads from the sibling .pub. cloudPrompt
// embeds the accepted type+blob verbatim in a double-quoted shell
// argument, so an accepted value must hold no character that breaks that
// quoting or splits the line (else shell injection into the prompt), and
// must re-validate identically (else a launch strands between prepare and
// prompt).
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
		// Exactly type, one space, blob: no comment, metacharacter, or
		// second key line.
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
		// Blob is base64 alphabet + padding only. Non-canonical trailing
		// bits (e.g. "...01=", tolerated by DecodeString) are inert since
		// the text is embedded verbatim, never re-decoded, so only the
		// charset is asserted.
		for _, r := range fields[1] {
			if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '/' || r == '=') {
				t.Fatalf("validPubkey(%q) accepted non-base64 char %q in blob %q", in, r, fields[1])
			}
		}
		// The accepted line re-validates to itself.
		again, err := validPubkey(got)
		if err != nil || again != got {
			t.Fatalf("validPubkey round-trip: validPubkey(%q) = %q, %v; want %q (from %q)", got, again, err, got, in)
		}
		// The value cloudPrompt embeds in a double-quoted shell argument
		// must not terminate that quoting or expand inside it.
		prompt, err := cloudPrompt(NtfyRendezvous{&ntfy.Client{Base: "https://ntfy.sh/"}}, "sortie-fuzz", in, 1, "", false)
		if err != nil {
			t.Fatalf("validPubkey accepted %q but cloudPrompt rejected it: %v", in, err)
		}
		if !strings.Contains(prompt, `--ssh-authorized-keys="`+got+`"`) {
			t.Fatalf("cloudPrompt(%q) does not embed accepted key verbatim", in)
		}
	})
}
