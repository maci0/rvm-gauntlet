package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// DeployKeyIDsByTitle lists a repo's keys once and groups them by NFC title,
// so a sweep of many sessions costs one listing, not one per session.
func TestDeployKeyIDsByTitleGroupsOneListing(t *testing.T) {
	lists := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/zos/keys", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method %s, want GET", r.Method)
			return
		}
		if r.URL.Query().Get("page") == "1" {
			lists++
			_ = json.NewEncoder(w).Encode([]deployKey{
				{ID: 7, Title: "sortie 20261209-100000"},
				{ID: 8, Title: "sortie 20261209-110000"},
				{ID: 9, Title: "someone else"},
			})
			return
		}
		_ = json.NewEncoder(w).Encode([]deployKey{})
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "t")
	got, err := c.DeployKeyIDsByTitle(context.Background(), "maci0/zos")
	if err != nil {
		t.Fatalf("DeployKeyIDsByTitle = %v", err)
	}
	if lists != 1 {
		t.Errorf("listings = %d, want 1", lists)
	}
	for title, want := range map[string]int64{
		"sortie 20261209-100000": 7,
		"sortie 20261209-110000": 8,
		"someone else":           9,
	} {
		if ids := got[title]; len(ids) != 1 || ids[0] != want {
			t.Errorf("ids for %q = %v, want [%d]", title, ids, want)
		}
	}
}
