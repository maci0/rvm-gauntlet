package github

import (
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
}
