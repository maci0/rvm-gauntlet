package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Stale release tags must not accumulate in the cache forever: after a fetch
// of the current tag only keepCacheTags tag dirs per repo survive.
func TestFetchLatestPrunesStaleCacheTags(t *testing.T) {
	content := []byte("fake-binary")
	sum := sha256Hex(content)
	tag := "v2.0.0"
	binName := Gauntlet.Binary(tag)
	sumsName := Gauntlet.Checksums(tag)
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/gauntlet/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"assets": []map[string]string{
				{"name": binName, "browser_download_url": "https://github.com/dl/" + binName},
				{"name": sumsName, "browser_download_url": "https://github.com/dl/" + sumsName},
			},
		})
	})
	mux.HandleFunc("/dl/"+binName, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(content) })
	mux.HandleFunc("/dl/"+sumsName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sum + "  " + binName + "\n"))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "")
	cache := t.TempDir()
	repoDir := filepath.Join(cache, "releases", "maci0/gauntlet")
	// Pre-seed four stale tags with increasing mtimes (oldest first).
	for i, old := range []string{"v0.1.0", "v0.2.0", "v0.3.0", "v0.4.0"} {
		d := filepath.Join(repoDir, old)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "bin"), []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := time.Unix(1_700_000_000+int64(i)*3600, 0)
		if err := os.Chtimes(d, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, _, err := c.FetchLatest(context.Background(), Gauntlet, cache); err != nil {
		t.Fatalf("FetchLatest = %v", err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, tag, binName)); err != nil {
		t.Errorf("current tag pruned: %v", err)
	}
	for _, gone := range []string{"v0.1.0", "v0.2.0", "v0.3.0"} {
		if _, err := os.Stat(filepath.Join(repoDir, gone)); !os.IsNotExist(err) {
			t.Errorf("stale tag %s kept (stat err = %v), want pruned", gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(repoDir, "v0.4.0")); err != nil {
		t.Errorf("newest other tag pruned: %v", err)
	}
}
