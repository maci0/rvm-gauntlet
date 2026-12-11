package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// releaseServer serves repo's latest release for tag on a TLS test server: the
// releases/latest document naming the binary and checksums assets, the binary's
// bytes, and a checksums file holding sum. inLatest and inBinary run inside
// those handlers, for tests that assert on the request or count downloads.
func releaseServer(t *testing.T, repo Asset, tag string, binary []byte, sum string, inLatest, inBinary func(*http.Request)) *httptest.Server {
	t.Helper()
	binName, sumsName := repo.Binary(tag), repo.Checksums(tag)
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/"+repo.Repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if inLatest != nil {
			inLatest(r)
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
		if inBinary != nil {
			inBinary(r)
		}
		_, _ = w.Write(binary)
	})
	mux.HandleFunc("/dl/"+sumsName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sum + "  " + binName + "\n"))
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return srv
}
