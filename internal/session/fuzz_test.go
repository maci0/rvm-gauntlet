package session

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// FuzzStoreLoad fuzzes Load, the parser for on-disk session files. A loaded
// session drives local file paths (bundle, logs) and remote shell commands,
// so any input Load accepts must satisfy the documented contract: the stored
// id matches the filename, backend and transport are known, and the file is
// exactly one strict JSON document with no trailing data.
func FuzzStoreLoad(f *testing.F) {
	const id = "20261207-150405"
	valid := `{"id":"20261207-150405","backend":"ssh","branch":"main","base":"abc123","repo":"o/r","dir":"/tmp/repo","workdir":"/workspace/repo","args":["--x"],"created":"2026-12-07T15:04:05Z"}`
	for _, s := range []string{
		valid,
		valid + "{}",
		valid + "\ngarbage",
		`{"id":"20261207-150405","backend":"bogus"}`,
		`{"id":"20261207-150405","backend":"grok","transport":"carrier-pigeon"}`,
		`{"id":"../evil","backend":"ssh"}`,
		`{"id":"other-id","backend":"ssh"}`,
		`{"id":"20261207-150405","backend":"ssh","unknown":1}`,
		`{"id":123,"backend":"ssh"}`,
		"",
		`null`,
		`[]`,
		`"x"`,
		`{`,
		valid[:len(valid)/2],
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		if len(in) > 1<<20 {
			return
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, id+".json"), in, 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Store{Dir: dir}.Load(id)
		if err != nil {
			return
		}
		if s.ID != id {
			t.Fatalf("Load accepted a filename/id mismatch: stored %q, file %s", s.ID, id)
		}
		if err := ValidateID(s.ID); err != nil {
			t.Fatalf("Load accepted an invalid id %q: %v", s.ID, err)
		}
		if !validID(s.ID) {
			t.Fatalf("Load accepted an id %q that is not a valid session name", s.ID)
		}
		switch s.Backend {
		case "agy", "grok", "ssh":
		default:
			t.Fatalf("Load accepted unknown backend %q", s.Backend)
		}
		switch s.Transport {
		case "", "tailcat", "ssh":
		default:
			t.Fatalf("Load accepted unknown transport %q", s.Transport)
		}
		// The accepted bytes must re-decode as exactly one strict document:
		// no unknown fields, no trailing second document or garbage.
		dec := json.NewDecoder(bytes.NewReader(in))
		dec.DisallowUnknownFields()
		var again Session
		if err := dec.Decode(&again); err != nil {
			t.Fatalf("Load accepted bytes a strict decode rejects (%v):\n%s", err, in)
		}
		var extra any
		if err := dec.Decode(&extra); err != io.EOF {
			t.Fatalf("Load accepted trailing data after the session document (second decode: %v):\n%s", err, in)
		}
	})
}
