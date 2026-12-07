package github

import "testing"

func TestChecksumForNFCNFD(t *testing.T) {
	sum := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	// NFD line (macOS-produced) must match NFC lookup and vice versa.
	text := []byte(sum + "  cafe\u0301\n")
	if got, err := checksumFor(text, "caf\u00e9"); err != nil || got != sum {
		t.Errorf("checksumFor(NFD line, NFC name) = %q, %v; want sum", got, err)
	}
	text2 := []byte(sum + "  caf\u00e9\n")
	if got, err := checksumFor(text2, "cafe\u0301"); err != nil || got != sum {
		t.Errorf("checksumFor(NFC line, NFD name) = %q, %v; want sum", got, err)
	}
}
