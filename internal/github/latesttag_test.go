package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// LatestTag applies FetchLatest's tag contract: a release document whose
// tag is not a plain token (path traversal, controls) is rejected at the
// tag lookup too, not only when the download derives asset names from it.
func TestLatestTagRejectsBadTag(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/zos/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "../evil"})
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "")
	if _, err := c.LatestTag(context.Background(), "maci0/zos"); err == nil || !strings.Contains(err.Error(), "bad release tag") {
		t.Errorf("LatestTag on traversal tag err = %v, want bad release tag", err)
	}
}
