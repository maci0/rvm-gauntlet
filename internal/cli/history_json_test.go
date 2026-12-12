package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/maci0/sortie/internal/session"
)

func TestHistoryJSONTimeline(t *testing.T) {
	var out bytes.Buffer
	app := &App{Out: &out, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}, json: true}
	target := &session.Session{ID: "20261211-122115", Backend: "ssh", Profile: "shell"}
	other := &session.Session{ID: "20261211-130000", Backend: "ssh", Profile: "shell"}
	code := 7
	app.record(other, "started", nil)
	app.record(target, "exited", &code)

	if err := app.dispatch(t.Context(), []string{"history", target.ID}); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Items []event `json:"items"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].ID != target.ID || result.Items[0].Action != "exited" ||
		result.Items[0].Code == nil || *result.Items[0].Code != code {
		t.Fatalf("history response = %s", out.Bytes())
	}
}
