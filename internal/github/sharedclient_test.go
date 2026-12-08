package github

import (
	"net/http"
	"sync/atomic"
	"testing"
)

// TestSharedDefaultHTTPClient pins the pooling fix: New and the zero-value
// fallback must share one *http.Client so one Transport pools connections
// across calls instead of a fresh Transport per request.
func TestSharedDefaultHTTPClient(t *testing.T) {
	t.Parallel()
	if a, b := New("x"), New("y"); a.http != b.http {
		t.Error("New clients do not share the default http client")
	}
	// assetClient copies the base before setting CheckRedirect, so the
	// shared client must stay unmodified.
	var blocked atomic.Bool
	hc := (&Client{}).assetClient(&blocked)
	if hc == defaultHTTPClient {
		t.Error("assetClient returned the shared client itself; redirect hook would mutate it")
	}
	if defaultHTTPClient.CheckRedirect != nil {
		t.Error("shared client mutated by assetClient")
	}
	if hc.CheckRedirect == nil {
		t.Error("assetClient lost its redirect hook")
	}
	// The idle pool is bounded: an unbounded Transport keeps one idle
	// connection per host for ls-scale polling with no total cap.
	tr, ok := defaultHTTPClient.Transport.(*http.Transport)

	if !ok {
		t.Fatalf("default transport is %T, want the bounded *http.Transport", defaultHTTPClient.Transport)
	}
	if tr.MaxIdleConns <= 0 || tr.MaxIdleConnsPerHost <= 0 || tr.IdleConnTimeout <= 0 {
		t.Errorf("idle pool unbounded: MaxIdleConns=%d MaxIdleConnsPerHost=%d IdleConnTimeout=%s",
			tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.IdleConnTimeout)
	}
}
