package cli

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

// The session data commands print exactly the fields their schema entries declare: adding or
// renaming one without the document leaves clients reading a field that vanishes.
func TestSessionJSONMatchesSchema(t *testing.T) {
	f := newFixture(t)
	object := func(t *testing.T, name string) map[string]json.RawMessage {
		t.Helper()
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(f.out.Bytes(), &doc); err != nil {
			t.Fatalf("%s: stdout %q is not one JSON document", name, f.out)
		}
		if got, want := keys(doc), fieldNames(schemaFor(t, name).OutputFields); !slices.Equal(got, want) {
			t.Errorf("%s fields %v, schema declares %v", name, got, want)
		}
		return doc
	}
	if err := f.run("-o", "json", "status", f.s.ID); err != nil {
		t.Fatalf("status: %v", err)
	}
	object(t, "status")
	var code exitCode
	if err := f.run("-o", "json", "wait", "--interval", "10ms", f.s.ID); !errors.As(err, &code) || code != 3 {
		t.Fatalf("wait = %v, want exit status 3", err)
	}
	object(t, "wait")
	if err := f.run("-o", "json", "pull", f.s.ID); err != nil {
		t.Fatalf("pull: %v", err)
	}
	var pull struct {
		Refs []map[string]json.RawMessage
	}
	doc := object(t, "pull")
	if json.Unmarshal(doc["refs"], &pull.Refs) != nil || len(pull.Refs) == 0 {
		t.Fatalf("pull refs %s", doc["refs"])
	}
	if got, want := keys(pull.Refs[0]), fieldNames(schemaFor(t, "pull").OutputFields[1].Items.Fields); !slices.Equal(got, want) {
		t.Errorf("pull ref fields %v, schema declares %v", got, want)
	}
	if err := f.run("-o", "json", "rm", f.s.ID); err != nil {
		t.Fatalf("rm: %v", err)
	}
	object(t, "rm")
}
