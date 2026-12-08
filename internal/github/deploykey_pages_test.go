package github

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// TestFindDeployKeyStopsPaging pins the early exit: a match on page 1
// must not cost a round trip per remaining page.
func TestFindDeployKeyStopsPaging(t *testing.T) {
	var gets atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gets.Add(1)
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// Every page is full (100 keys) except the last we assert never
		// reached; page 1 carries the match at its end.
		keys := make([]deployKey, deployKeyPageSize)
		for i := range keys {
			keys[i] = deployKey{ID: int64((page-1)*deployKeyPageSize + i + 1), Title: "other", Key: "ssh-ed25519 AAAAother"}
		}
		if page == 1 {
			keys[len(keys)-1] = deployKey{ID: 999, Title: "rvm-gauntlet x", Key: "ssh-ed25519 AAAAtest"}
		}
		_ = json.NewEncoder(w).Encode(keys)
	})
	c := testClient(t, h)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	id, err := c.FindDeployKey(ctx, "o/r", "rvm-gauntlet x", "ssh-ed25519 AAAAtest")
	if err != nil || id != 999 {
		t.Fatalf("FindDeployKey = %d, %v; want 999, nil", id, err)
	}
	if got := gets.Load(); got != 1 {
		t.Errorf("GET pages = %d, want 1 (match on page 1 must stop paging)", got)
	}
}
