package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/retry"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestRPCSleepAndTrustClockSeams pins two package-level seams in one
// virtual run: rpcSleep (mirrored from cli.App.Sleep via SetRPCSleep)
// steps the Connect retry backoff, and rpcNow (via rpcNowTime) stamps the
// trust file's decided_at — both were previously time.Now/time.Sleep on
// the no-Env paths (Status/Release/launch), so a seeded run could not
// replay them byte-for-byte.
func TestRPCSleepAndTrustClockSeams(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"composer":{"composer":{"status":"COMPOSER_STATUS_RUNNING","isArchived":false}}}`)
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC, oldBase, oldSleep, oldNow := rpcToken, rpcEndpoint, rpcHTTPClient, rpcBackoffBase, rpcSleep, rpcNow
	defer func() {
		rpcToken, rpcEndpoint, rpcHTTPClient, rpcBackoffBase, rpcSleep, rpcNow = oldTok, oldEP, oldHC, oldBase, oldSleep, oldNow
	}()
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = func() *http.Client { return srv.Client() }
	rpcBackoffBase = time.Hour // real timer would burn the hour; ctx bounds it
	var waits []time.Duration
	SetRPCSleep(func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if got := (grok{}).Status(ctx, &session.Session{Agent: "a"}); got != Running {
		t.Fatalf("Status after one 503 = %v, want Running (read retried)", got)
	}
	// Network.Max (30s) caps the 1h base — the recorded wait proves the
	// seam fired, not the cap value.
	if len(waits) != 1 || waits[0] != retry.Network.Max {
		t.Errorf("waits = %v, want [%s] through SetRPCSleep", waits, retry.Network.Max)
	}
	SetRPCSleep(nil)
	if rpcSleep != nil {
		t.Error("SetRPCSleep(nil) must clear rpcSleep (real timer)")
	}

	// trustGrokFolder (no clock arg) stamps decided_at from rpcNowTime:
	// the same injected instant the RPC Retry-After parse uses.
	t.Setenv("HOME", t.TempDir())
	when := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	rpcNow = func() time.Time { return when }
	if err := trustGrokFolder("/sim/repo"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok", "trusted_folders.toml"))
	want := "decided_at = " + strconv.FormatInt(when.Unix(), 10)
	if !strings.Contains(string(b), want) {
		t.Errorf("trust decided_at = %q, want %q (rpcNowTime, not host clock)", b, want)
	}
}
