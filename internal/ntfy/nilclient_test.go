package ntfy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPollNilHTTPClientUsesDefault(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"event":"message","message":"tailcat=`+addr+`"}`)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/"}
	got, err := c.poll(context.Background(), "topic")
	if err != nil || got != addr {
		t.Errorf("poll with nil HTTP = %q, %v; want %q, nil", got, err, addr)
	}
}
