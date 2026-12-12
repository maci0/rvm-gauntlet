package github

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPinnedRelease(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/tags/v1" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"tag_name":"v2"}`)
	}))
	defer srv.Close()
	c := tlsTestClient(srv, "")
	for _, tag := range []string{"v1", "../latest"} {
		if _, err := c.release(t.Context(), "o/r", tag); err == nil {
			t.Errorf("accepted %q", tag)
		}
	}
}
