package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// LatestRelease + FetchRelease must share one releases/latest fetch:
// update checks the tag from that document, then downloads from it, so
// the checked tag and the downloaded tag are the same document (and the
// API is hit once, not twice).
func TestLatestReleaseThenFetchReleaseFetchesOnce(t *testing.T) {
	binaryContent := []byte("fake-self-binary")
	sum := sha256.Sum256(binaryContent)
	sumHex := hex.EncodeToString(sum[:])
	tag := "v2.0.0"
	binName := Self.Binary(tag)
	sumsName := Self.Checksums(tag)
	var latestHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/rvm-gauntlet/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		latestHits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"assets": []map[string]string{
				{"name": binName, "browser_download_url": "https://github.com/dl/" + binName},
				{"name": sumsName, "browser_download_url": "https://github.com/dl/" + sumsName},
			},
		})
	})
	mux.HandleFunc("/dl/"+binName, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(binaryContent) })
	mux.HandleFunc("/dl/"+sumsName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sumHex + "  " + binName + "\n"))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "")
	cache := t.TempDir()
	rel, err := c.LatestRelease(context.Background(), Self.Repo)
	if err != nil {
		t.Fatalf("LatestRelease = %v", err)
	}
	if rel.Tag != tag {
		t.Fatalf("LatestRelease tag = %q, want %q", rel.Tag, tag)
	}
	path, gotTag, gotSum, err := c.FetchRelease(context.Background(), Self, cache, rel)
	if err != nil {
		t.Fatalf("FetchRelease = %v", err)
	}
	if gotTag != tag || gotSum != sumHex {
		t.Errorf("FetchRelease tag/sum = %q/%q, want %q/%q", gotTag, gotSum, tag, sumHex)
	}
	if want := filepath.Join(cache, "releases", "maci0/rvm-gauntlet", tag, binName); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if n := latestHits.Load(); n != 1 {
		t.Errorf("releases/latest hits = %d, want 1 (LatestRelease + FetchRelease share the fetch)", n)
	}
}

// An empty Release (no document fetched) must fail without network
// guessing: the binary/checksum asset names derive from its tag, which
// matches nothing.
func TestFetchReleaseEmptyReleaseFails(t *testing.T) {
	c := New("")
	if _, _, _, err := c.FetchRelease(context.Background(), Self, t.TempDir(), Release{}); err == nil {
		t.Error("FetchRelease(empty Release) succeeded, want lacks-assets error")
	}
}
