package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// latestRelease applies FetchLatest's tag contract: a release document whose
// tag is not a plain token (path traversal, controls) is rejected at the
// tag lookup too, not only when the download derives asset names from it.
func TestLatestReleaseRejectsBadTag(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/zos/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "../evil"})
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "")
	if _, err := c.latestRelease(context.Background(), "maci0/zos"); err == nil || !strings.Contains(err.Error(), "bad release tag") {
		t.Errorf("latestRelease on traversal tag err = %v, want bad release tag", err)
	}
}
