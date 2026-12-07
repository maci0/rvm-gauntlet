package github

import "testing"

func TestTokenEnvTrim(t *testing.T) {
	t.Setenv("GH_TOKEN", "   ")
	t.Setenv("GITHUB_TOKEN", "  padded-token  ")
	got, err := Token()
	if err != nil || got != "padded-token" {
		t.Errorf("Token() = %q, %v; want trimmed GITHUB_TOKEN", got, err)
	}
	t.Setenv("GH_TOKEN", "  gh-token ")
	t.Setenv("GITHUB_TOKEN", "fallback")
	if got, _ := Token(); got != "gh-token" {
		t.Errorf("Token() = %q, want trimmed GH_TOKEN", got)
	}
}

func TestChecksumFor(t *testing.T) {
	sum := "46a243659c28249f42702ecad4af136a388d5c8f7a77a7eaaa77f98495d5ba61"
	text := []byte("deadbeef  short\n" + sum + "  gauntlet_1.0.0_linux_amd64\n" +
		"46A243659C28249F42702ECAD4AF136A388D5C8F7A77A7EAAA77F98495D5BA61 *bin.exe\n")
	for name, want := range map[string]string{
		"gauntlet_1.0.0_linux_amd64": sum,
		"bin.exe":                    sum, // binary-mode marker and upper case
		"short":                      "",  // not a SHA-256
		"missing":                    "",
	} {
		got, err := ChecksumFor(text, name)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ChecksumFor(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestAssetNames(t *testing.T) {
	if got := Gauntlet.Binary("v1.52.1"); got != "gauntlet_1.52.1_linux_amd64" {
		t.Errorf("gauntlet asset %q", got)
	}
	if got := Microagent.Checksums("v0.34.1"); got != "microagent-v0.34.1-x86_64-linux-musl.sha256" {
		t.Errorf("microagent checksums %q", got)
	}
}

func TestChecksumForSpacedName(t *testing.T) {
	sum := "46a243659c28249f42702ecad4af136a388d5c8f7a77a7eaaa77f98495d5ba61"
	text := []byte(sum + "  my file.bin\n" + sum + " *other file.bin\n")
	for name, want := range map[string]string{"my file.bin": sum, "other file.bin": sum, "my": ""} {
		got, err := ChecksumFor(text, name)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ChecksumFor(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
}
