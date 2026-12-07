package ntfy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWaitAddressConflicting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "{\"event\":\"message\",\"message\":\"tailcat=%s\"}\n", addr)
		fmt.Fprintf(w, "{\"event\":\"message\",\"message\":\"tailcat=%s\"}\n", "tcZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ")
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: srv.Client()}
	if _, err := c.WaitAddress(context.Background(), "topic", 30*time.Second, func() error { return nil }); err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatalf("conflicting addresses: err = %v, want refusal", err)
	}
}

func TestWaitAddressLongLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"event":"message","message":"`+strings.Repeat("x", 200_000)+`"}`)
		fmt.Fprintf(w, "{\"event\":\"message\",\"message\":\"tailcat=%s\"}\n", addr)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: srv.Client()}
	got, err := c.WaitAddress(context.Background(), "topic", 30*time.Second, func() error { return nil })
	if err != nil || got != addr {
		t.Fatalf("after long line = %q, %v; want %q", got, err, addr)
	}
}
