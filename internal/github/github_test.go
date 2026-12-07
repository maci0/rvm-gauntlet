package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func sha256hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestTokenEnvTrim(t *testing.T) {
	t.Setenv("GH_TOKEN", "   ")
	t.Setenv("GITHUB_TOKEN", "  padded-token  ")
	got, err := Token()
	if err != nil || got != "padded-token" {
		t.Errorf("Token() = %q, %v; want trimmed GITHUB_TOKEN", got, err)
	}
	t.Setenv("GH_TOKEN", "  gh-token ")
	t.Setenv("GITHUB_TOKEN", "fallback")
	if got, _ := Token(); got != "gh-token" {
		t.Errorf("Token() = %q, want trimmed GH_TOKEN", got)
	}
}

func TestChecksumFor(t *testing.T) {
	t.Parallel()
	sum := "46a243659c28249f42702ecad4af136a388d5c8f7a77a7eaaa77f98495d5ba61"
	text := []byte("deadbeef  short\n" + sum + "  gauntlet_1.0.0_linux_amd64\n" +
		"46A243659C28249F42702ECAD4AF136A388D5C8F7A77A7EAAA77F98495D5BA61 *bin.exe\n")
	for name, want := range map[string]string{
		"gauntlet_1.0.0_linux_amd64": sum,
		"bin.exe":                    sum, // binary-mode marker and upper case
		"short":                      "",  // not a SHA-256
		"missing":                    "",
	} {
		got, err := checksumFor(text, name)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ChecksumFor(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	// a 64-char non-hex digest must not be accepted as a checksum
	bad := strings.Repeat("z", 64) + "  evil\n"
	if _, err := checksumFor([]byte(bad), "evil"); err == nil {
		t.Error("ChecksumFor accepted a non-hex 64-char digest")
	}
	// a wrong-name line with a valid digest does not count for another name
	if _, err := checksumFor(text, "gauntlet_1.0.0_linux_amd64 "); err == nil {
		t.Error("ChecksumFor matched a name with a trailing space")
	}
}

func TestAssetNames(t *testing.T) {
	t.Parallel()
	if got := Gauntlet.Binary("v1.52.1"); got != "gauntlet_1.52.1_linux_amd64" {
		t.Errorf("gauntlet asset %q", got)
	}
	if got := Gauntlet.Binary("1.52.1"); got != "gauntlet_1.52.1_linux_amd64" {
		t.Errorf("gauntlet asset without v prefix %q", got)
	}
	if got := Gauntlet.Checksums("v1.52.1"); got != "checksums.txt" {
		t.Errorf("gauntlet checksums %q", got)
	}
	if got := Microagent.Binary("v0.34.1"); got != "microagent-v0.34.1-x86_64-linux-musl" {
		t.Errorf("microagent binary %q", got)
	}
	if got := Microagent.Checksums("v0.34.1"); got != "microagent-v0.34.1-x86_64-linux-musl.sha256" {
		t.Errorf("microagent checksums %q", got)
	}
	wantSelf := "rvm-gauntlet_1.2.3_" + runtime.GOOS + "_" + runtime.GOARCH
	if got := Self.Binary("v1.2.3"); got != wantSelf {
		t.Errorf("self asset %q, want %q", got, wantSelf)
	}
	if got := Self.Checksums("v1.2.3"); got != "checksums.txt" {
		t.Errorf("self checksums %q", got)
	}
}

func TestSHA256Hex(t *testing.T) {
	if got := sha256Hex(nil); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Errorf("sha256Hex(empty) = %s", got)
	}
	if got := sha256Hex([]byte("abc")); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("sha256Hex(abc) = %s", got)
	}
}

func TestTransient(t *testing.T) {
	for code, want := range map[int]bool{200: false, 400: false, 401: false, 403: false, 404: false, 429: true, 500: true, 502: true, 503: true} {
		if got := transient(code); got != want {
			t.Errorf("transient(%d) = %v, want %v", code, got, want)
		}
	}
}

func TestTokenEnvPrecedence(t *testing.T) {
	t.Setenv("GH_TOKEN", "gh-token")
	t.Setenv("GITHUB_TOKEN", "other")
	if got, err := Token(); err != nil || got != "gh-token" {
		t.Errorf("Token with both set = %q, %v; want gh-token", got, err)
	}
	t.Setenv("GH_TOKEN", "")
	if got, err := Token(); err != nil || got != "other" {
		t.Errorf("Token with only GITHUB_TOKEN = %q, %v; want other", got, err)
	}
}

// fetchServer serves one release (apiBase is a const, so FetchLatest's api call goes to a handler
// only through a transport rewrite in TestFetchLatestUsesClient... see below) — here we test the
// download/cache core through an httptest server via Client.download and manual cache layout is
// covered by FetchLatest-with-rewritten-transport.
func TestDownloadAndCacheHelpers(t *testing.T) {
	content := []byte("binary-bytes")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/ok" {
			_, _ = w.Write(content)
			return
		}
		if r.URL.Path == "/releases/notfound" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := tlsTestClient(srv, "tok")
	// download validates the URL before fetching, so use the production shape
	// (https on github.com); the transport rewrites the dial to the test server.
	b, err := c.download(context.Background(), "https://github.com/releases/ok")
	if err != nil || string(b) != string(content) {
		t.Errorf("download ok = %q, %v", b, err)
	}
	if _, err := c.download(context.Background(), "https://github.com/releases/notfound"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("download 404 err = %v, want 404", err)
	}
	// production allowlist still refuses this host when trustedHosts is unset
	if _, err := New("tok").download(context.Background(), srv.URL+"/ok"); err == nil || !strings.Contains(err.Error(), "untrusted") {
		t.Errorf("download from untrusted host err = %v, want refusal", err)
	}
}

// testHost extracts the hostname (no port) from an httptest server URL for trustedHosts.
func testHost(t *testing.T, serverURL string) string {
	t.Helper()
	u, err := neturl.Parse(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Hostname()
}

// rewriteTransport dials the local TLS test server for every host while leaving
// the URL untouched, so production URL validation (safeDownloadURL: https on a
// trusted host) sees the real github.com URLs the API returns. The server is
// TLS (NewTLSServer) and its cert is trusted via srv.Client().Transport.
type rewriteTransport struct {
	base string
	next http.RoundTripper
}

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r2 := req.Clone(req.Context())
	// Every github host (apiBase, asset URLs) is rewritten to the test server; paths carry over.
	r2.URL.Scheme = "https"
	r2.URL.Host = strings.TrimPrefix(rt.base, "https://")
	next := rt.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(r2)
}

// tlsTestClient returns a client wired to srv (a TLS test server).
func tlsTestClient(srv *httptest.Server, token string) *Client {
	c := New(token)
	c.http = &http.Client{Transport: rewriteTransport{base: srv.URL, next: srv.Client().Transport}}
	return c
}

func TestFetchLatestVerifiedAndCached(t *testing.T) {
	binaryContent := []byte("fake-gauntlet-binary")
	sum := sha256Hex(binaryContent)
	tag := "v1.52.1"
	binName := Gauntlet.Binary(tag)
	sumsName := Gauntlet.Checksums(tag)
	var binHits int
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/gauntlet/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sekret" {
			t.Errorf("api auth header %q", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"assets": []map[string]string{
				{"name": binName, "browser_download_url": "https://github.com/dl/" + binName},
				{"name": sumsName, "browser_download_url": "https://github.com/dl/" + sumsName},
			},
		})
	})
	mux.HandleFunc("/dl/"+binName, func(w http.ResponseWriter, r *http.Request) {
		binHits++
		_, _ = w.Write(binaryContent)
	})
	mux.HandleFunc("/dl/"+sumsName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sum + "  " + binName + "\n"))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "sekret")
	cache := t.TempDir()
	path, gotTag, gotSum, err := c.FetchLatest(context.Background(), Gauntlet, cache)
	if err != nil {
		t.Fatalf("FetchLatest = %v", err)
	}
	if gotTag != tag || gotSum != sum {
		t.Errorf("FetchLatest tag/sum = %q/%q, want %q/%q", gotTag, gotSum, tag, sum)
	}
	wantPath := filepath.Join(cache, "releases", "maci0/gauntlet", tag, binName)
	if path != wantPath {
		t.Errorf("path = %q, want %q", path, wantPath)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != string(binaryContent) {
		t.Errorf("cached binary %q, %v", b, err)
	}
	// second call re-verifies cache and must not re-download the binary
	if _, _, _, err := c.FetchLatest(context.Background(), Gauntlet, cache); err != nil {
		t.Fatalf("second FetchLatest = %v", err)
	}
	if binHits != 1 {
		t.Errorf("binary downloads = %d, want 1 (cache hit)", binHits)
	}
}

func TestFetchLatestRejectsBadChecksum(t *testing.T) {
	tag := "v1.0.0"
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
	mux.HandleFunc("/dl/"+binName, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("evil")) })
	mux.HandleFunc("/dl/"+sumsName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sha256Hex([]byte("good")) + "  " + binName + "\n"))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "")
	cache := t.TempDir()
	if _, _, _, err := c.FetchLatest(context.Background(), Gauntlet, cache); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("FetchLatest bad sum err = %v, want checksum mismatch", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "releases", "maci0/gauntlet", tag, binName)); err == nil {
		t.Error("FetchLatest cached a binary whose checksum mismatched")
	}
}

func TestFetchLatestMissingAsset(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/gauntlet/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v9.9.9", "assets": []map[string]string{}})
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "")
	if _, _, _, err := c.FetchLatest(context.Background(), Gauntlet, t.TempDir()); err == nil || !strings.Contains(err.Error(), "lacks") {
		t.Errorf("FetchLatest missing asset err = %v, want lacks", err)
	}
}

func TestDeleteDeployKey404IsSuccess(t *testing.T) {
	status := http.StatusNotFound
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || !strings.HasSuffix(r.URL.Path, "/repos/maci0/zos/keys/42") {
			t.Errorf("delete request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	c := tlsTestClient(srv, "")
	if err := c.DeleteDeployKey(context.Background(), "maci0/zos", 42); err != nil {
		t.Errorf("DeleteDeployKey 404 = %v, want nil", err)
	}
	status = http.StatusForbidden
	if err := c.DeleteDeployKey(context.Background(), "maci0/zos", 42); err == nil {
		t.Error("DeleteDeployKey 403 succeeded")
	}
}

func TestLatestTagAndAddDeployKey(t *testing.T) {
	var sawBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/maci0/zos/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": "v2.0.0"})
	})
	// AddDeployKey lists keys first (GET), then creates (POST): serve both on one path.
	// Encoding the created key as a map would also satisfy the "id" decode, but answering
	// the list with that object fails its []deployKey decode before the POST is reached.
	mux.HandleFunc("/repos/maci0/zos/keys", func(w http.ResponseWriter, r *http.Request) {
		// AddDeployKey lists first (GET, idempotent reconcile), then POSTs to create.
		switch r.Method {
		case http.MethodGet:
			// AddDeployKey lists first (findDeployKey) to adopt a key a lost
			// POST response already created; empty list means create it.
			if sawBody != nil {
				t.Errorf("list after create")
			}
			_ = json.NewEncoder(w).Encode([]deployKey{})
		case http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&sawBody)
			_ = json.NewEncoder(w).Encode(map[string]int64{"id": 99})
		default:
			t.Errorf("method %s", r.Method)
		}
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := tlsTestClient(srv, "t")
	tag, err := c.LatestTag(context.Background(), "maci0/zos")
	if err != nil || tag != "v2.0.0" {
		t.Errorf("LatestTag = %q, %v", tag, err)
	}
	id, err := c.AddDeployKey(context.Background(), "maci0/zos", "rvm-gauntlet x", "ssh-ed25519 AAAA")
	if err != nil || id != 99 {
		t.Errorf("AddDeployKey = %d, %v", id, err)
	}
	if sawBody["title"] != "rvm-gauntlet x" || sawBody["key"] != "ssh-ed25519 AAAA" || sawBody["read_only"] != false {
		t.Errorf("AddDeployKey body = %v", sawBody)
	}
}

func TestChecksumForSpacedName(t *testing.T) {
	sum := "46a243659c28249f42702ecad4af136a388d5c8f7a77a7eaaa77f98495d5ba61"
	text := []byte(sum + "  my file.bin\n" + sum + " *other file.bin\n")
	for name, want := range map[string]string{"my file.bin": sum, "other file.bin": sum, "my": ""} {
		got, err := checksumFor(text, name)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ChecksumFor(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestDownloadRejectsUntrustedURL(t *testing.T) {
	c := New("")
	for _, u := range []string{
		"http://github.com/x",
		"https://evil.example/x",
		"https://127.0.0.1/x",
		"ftp://github.com/x",
	} {
		if _, err := c.download(context.Background(), u); err == nil {
			t.Errorf("download(%q) succeeded, want refusal", u)
		}
	}
	for _, u := range []string{
		"https://github.com/x",
		"https://objects.githubusercontent.com/x",
		"https://foo.githubusercontent.com/x",
	} {
		if err := safeDownloadURL(u); err != nil {
			t.Errorf("safeDownloadURL(%q) = %v, want nil", u, err)
		}
	}
}
