package ntfy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPollErrorIncludesBodySnippet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"code":40001,"message":"topic invalid"}`)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: http.DefaultClient}
	_, err := c.poll(context.Background(), "t")
	if err == nil || !strings.Contains(err.Error(), "400 Bad Request") || !strings.Contains(err.Error(), "topic invalid") {
		t.Errorf("poll error = %v, want status + body snippet", err)
	}
}

func TestPollEscapesTopic(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		fmt.Fprintln(w, `{"event":"open"}`)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: http.DefaultClient}
	if _, err := c.poll(context.Background(), "a/b?x=1"); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/a%2Fb%3Fx=1/json" {
		t.Errorf("escaped path = %q, want topic as one segment", gotPath)
	}
}

// A multi-byte rune straddling the 512-byte snippet cap must not surface as
// mojibake: the GitHub and Connect clients route error bodies through
// textbound, so ntfy matches them.
func TestPollErrorSnippetRuneSafe(t *testing.T) {
	body := strings.Repeat("é", 300) // 600 bytes; a raw 512 cut splits a rune
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: http.DefaultClient}
	_, err := c.poll(context.Background(), "t")
	if err == nil || strings.Contains(err.Error(), "\ufffd") {
		t.Errorf("poll error = %v, want no replacement rune from the cut", err)
	}
}
