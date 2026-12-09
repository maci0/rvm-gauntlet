package session

import (
	"os"
	"path/filepath"
	"testing"
)

// A session file exactly as v0.1.1 wrote it (same JSON keys, indented,
// omitempty fields dropped) must still load in this build: the schema is
// only additive.
func TestLoadLegacySessionFile(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	body := "{\n" +
		"  \"id\": \"1207-155553\",\n" +
		"  \"backend\": \"ssh\",\n" +
		"  \"transport\": \"ssh\",\n" +
		"  \"addr\": \"box.example.com:22\",\n" +
		"  \"user\": \"u\",\n" +
		"  \"branch\": \"main\",\n" +
		"  \"base\": \"0123456789abcdef0123456789abcdef01234567\",\n" +
		"  \"repo\": \"o/r\",\n" +
		"  \"dir\": \"/repos/r\",\n" +
		"  \"workdir\": \"~/.sortie/1207-155553/r\",\n" +
		"  \"args\": [\n" +
		"    \"--once\"\n" +
		"  ],\n" +
		"  \"created\": \"2026-12-07T15:55:53Z\"\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(st.Dir, "1207-155553.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := st.Load("1207-155553")
	if err != nil {
		t.Fatalf("legacy v0.1.1 file: %v", err)
	}
	if s.Repo != "o/r" || s.Workdir == "" || len(s.Args) != 1 {
		t.Errorf("legacy file round-trip: %+v", s)
	}
	all, err := st.List()
	if err != nil || len(all) != 1 {
		t.Errorf("List over legacy file: %v, %d sessions", err, len(all))
	}
}
