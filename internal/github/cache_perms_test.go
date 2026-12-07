package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The release cache holds binaries update/launch execute; the dirs
// fetchRelease creates must not be group/other accessible (0700, like the
// session store), so no other local user can list or traverse the tree.
func TestFetchReleaseCacheDirsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix modes")
	}
	binaryContent := []byte("fake-self-binary")
	sum := sha256.Sum256(binaryContent)
	sumHex := hex.EncodeToString(sum[:])
	tag := "v2.0.0"
	binName := Self.Binary(tag)
	sumsName := Self.Checksums(tag)
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/rvm-gauntlet/releases/latest", func(w http.ResponseWriter, r *http.Request) {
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
	if _, _, _, err := c.FetchRelease(context.Background(), Self, cache, rel); err != nil {
		t.Fatalf("FetchRelease = %v", err)
	}
	for _, relDir := range []string{
		filepath.Join(cache, "releases"),
		filepath.Join(cache, "releases", "maci0"),
		filepath.Join(cache, "releases", "maci0", "rvm-gauntlet"),
		filepath.Join(cache, "releases", "maci0", "rvm-gauntlet", tag),
	} {
		fi, err := os.Stat(relDir)
		if err != nil {
			t.Fatalf("stat %s: %v", relDir, err)
		}
		if perm := fi.Mode().Perm(); perm&0o077 != 0 {
			t.Errorf("%s mode = %#o, want no group/other bits (0700)", relDir, perm)
		}
	}
}
