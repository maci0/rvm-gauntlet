package github

import (
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestChecksumForBOM(t *testing.T) {
	t.Parallel()
	sum := strings.Repeat("ab", 32)
	got, err := checksumFor([]byte("\ufeff"+sum+"  gauntlet_1.0_linux_amd64\n"), "gauntlet_1.0_linux_amd64")
	if err != nil || got != sum {
		t.Errorf("checksumFor BOM = %q, %v; want %q", got, err, sum)
	}
}

func TestSameDeployKeyMaterial(t *testing.T) {
	t.Parallel()
	// same() is what FindDeployKey checks per listed key, with the caller's
	// title/key normalized once (NFC title, type+blob material).
	same := func(title, key string, k deployKey) bool {
		return sameDeployKey(norm.NFC.String(title), deployKeyMaterial(key), k)
	}
	// Server echo may carry a comment; material is type+blob.
	if !same("t", "ssh-ed25519 AAAA", deployKey{Title: "t", Key: "ssh-ed25519 AAAA comment"}) {
		t.Error("sameDeployKey missed key with server comment")
	}
	// NFC/NFD title equivalence.
	if !same("caf\u00e9", "ssh-ed25519 AAAA", deployKey{Title: "cafe\u0301", Key: "ssh-ed25519 AAAA"}) {
		t.Error("sameDeployKey missed NFC/NFD title")
	}
	// Different blob still differs.
	if same("t", "ssh-ed25519 AAAA", deployKey{Title: "t", Key: "ssh-ed25519 BBBB"}) {
		t.Error("sameDeployKey matched different blob")
	}
}
