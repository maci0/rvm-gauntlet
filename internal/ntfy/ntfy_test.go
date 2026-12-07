package ntfy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const addr = "tcABCDEFGHIJKLMNOPQRSTUVWXYZ012345"

func TestWaitAddress(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/topic/json" || r.URL.Query().Get("poll") != "1" {
			http.NotFound(w, r)
			return
		}
		if polls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests) // retried, like ntfy.sh rate limiting
			return
		}
		fmt.Fprintln(w, `{"event":"open"}`)
		fmt.Fprintln(w, `not json`)
		fmt.Fprintf(w, `{"event":"message","message":"tailcat=%s"}`+"\n", addr)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: srv.Client(), PollEvery: 10 * time.Millisecond}
	got, err := c.WaitAddress(context.Background(), "topic", 30*time.Second, func() error { return nil })
	if err != nil || got != addr {
		t.Fatalf("WaitAddress = %q, %v; want %q", got, err, addr)
	}
}

func TestWaitAddressAgentDied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: srv.Client()}
	dead := errors.New("agent failed")
	if _, err := c.WaitAddress(context.Background(), "t", time.Minute, func() error { return dead }); !errors.Is(err, dead) {
		t.Errorf("err %v, want the alive error", err)
	}
}

func TestNewTopic(t *testing.T) {
	a, b := NewTopic(), NewTopic()
	if a == b || !strings.HasPrefix(a, "rvm-") || len(a) != len("rvm-")+32 {
		t.Errorf("topics %q %q", a, b)
	}
}
