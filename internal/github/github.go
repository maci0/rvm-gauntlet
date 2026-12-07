// Package github talks to the GitHub REST API: release downloads and repo deploy keys.
package github

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/retry"
)

const (
	apiBase = "https://api.github.com"
	// HostKey pins github.com's ed25519 SSH host key for the VM's deploy-key alias.
	HostKey = "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	// maxAssetBytes caps one release download; the binaries are tens of MB.
	maxAssetBytes = 512 << 20
	// maxSumsBytes caps a checksums file: one short line per asset, so this is generous.
	maxSumsBytes = 16 << 20
	httpTimeout  = 5 * time.Minute
)

// Token reads GH_TOKEN or GITHUB_TOKEN, else asks the gh CLI, which keeps its token in the system
// keyring where no API reaches it.
func Token() (string, error) {
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v, nil
		}
	}
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		return "", errors.New("no GitHub token: set GH_TOKEN or run gh auth login")
	}
	return strings.TrimSpace(string(out)), nil
}

// Client is an authenticated GitHub API client.
type Client struct {
	token string
	http  *http.Client
}

// New returns a client for token; an empty token makes anonymous calls (rate-limited to 60 an hour).
func New(token string) *Client {
	return &Client{token: token, http: &http.Client{Timeout: httpTimeout}}
}

// transient reports whether an HTTP status is worth retrying.
func transient(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

func (c *Client) api(ctx context.Context, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	return retry.Do(ctx, retry.Network, func() error {
		req, err := http.NewRequestWithContext(ctx, method, apiBase+path, bytes.NewReader(payload))
		if err != nil {
			return retry.Permanent(err)
		}
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			err := fmt.Errorf("GitHub %s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(msg)))
			if transient(resp.StatusCode) {
				return err
			}
			return retry.Permanent(err)
		}
		if out == nil {
			return nil
		}
		return json.NewDecoder(resp.Body).Decode(out)
	})
}

func (c *Client) download(ctx context.Context, url string) ([]byte, error) {
	// Asset URLs come from the API response; only follow them to GitHub's own hosts, so a
	// compromised or spoofed release document cannot bounce the client (with no token attached)
	// to an arbitrary internal/metadata endpoint.
	u, err := neturl.Parse(url)
	if err != nil || u.Scheme != "https" || (u.Hostname() != "github.com" && u.Hostname() != "objects.githubusercontent.com" && u.Hostname() != "api.github.com") {
		return nil, fmt.Errorf("refusing download from untrusted URL %q", url)
	}
	var b []byte
	err = retry.Do(ctx, retry.Network, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return retry.Permanent(err)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err := fmt.Errorf("GET %s: %s", url, resp.Status)
			if transient(resp.StatusCode) {
				return err
			}
			return retry.Permanent(err)
		}
		b, err = io.ReadAll(io.LimitReader(resp.Body, maxSumsBytes+1))
		if err == nil && len(b) > maxSumsBytes {
			err = fmt.Errorf("asset larger than %d bytes", maxSumsBytes)
		}
		return err
	})
	return b, err
}

// downloadTo streams a release binary to dst (a .tmp sibling the caller renames), hashing as it goes
// so the tens-of-MB payload never sits whole in memory. The byte cap is checked on what arrived:
// LimitReader alone would silently truncate an oversized body.
func (c *Client) downloadTo(ctx context.Context, url, dst string) (string, error) {
	var sum string
	err := retry.Do(ctx, retry.Network, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return retry.Permanent(err)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err := fmt.Errorf("GET %s: %s", url, resp.Status)
			if transient(resp.StatusCode) {
				return err
			}
			return retry.Permanent(err)
		}
		f, err := os.Create(dst)
		if err != nil {
			return retry.Permanent(err)
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxAssetBytes+1))
		if err == nil && n > maxAssetBytes {
			err = fmt.Errorf("download exceeds %d bytes", maxAssetBytes)
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		sum = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	if err != nil {
		os.Remove(dst)
		return "", err
	}
	return sum, nil
}

// fileSHA256 hashes a cached binary by streaming it, not by loading it whole.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return hashReader(f)
}

func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Asset names one release binary (linux x86_64 for Gauntlet and Microagent, the local OS/arch for
// Self) and the checksum file that covers it.
type Asset struct {
	Repo      string
	Binary    func(tag string) string
	Checksums func(tag string) string
}

// Gauntlet and Microagent are the two tools a run installs on the machine.
var (
	Gauntlet = Asset{
		Repo:      "maci0/gauntlet",
		Binary:    func(tag string) string { return "gauntlet_" + strings.TrimPrefix(tag, "v") + "_linux_amd64" },
		Checksums: func(string) string { return "checksums.txt" },
	}
	// Self is this tool, for update.
	Self = Asset{
		Repo: "maci0/rvm-gauntlet",
		Binary: func(tag string) string {
			return "rvm-gauntlet_" + strings.TrimPrefix(tag, "v") + "_" + runtime.GOOS + "_" + runtime.GOARCH
		},
		Checksums: func(string) string { return "checksums.txt" },
	}
	Microagent = Asset{
		Repo:      "maci0/microagent",
		Binary:    func(tag string) string { return "microagent-" + tag + "-x86_64-linux-musl" },
		Checksums: func(tag string) string { return "microagent-" + tag + "-x86_64-linux-musl.sha256" },
	}
)

// FetchLatest downloads a's binary from the repo's latest release into cacheDir, verified against the
// release's checksum file, and returns its path, tag and SHA-256. A cached copy is re-verified.
func (c *Client) FetchLatest(ctx context.Context, a Asset, cacheDir string) (path, tag, sum string, err error) {
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := c.api(ctx, http.MethodGet, "/repos/"+a.Repo+"/releases/latest", nil, &rel); err != nil {
		return "", "", "", err
	}
	bin, sums := a.Binary(rel.Tag), a.Checksums(rel.Tag)
	urls := map[string]string{}
	for _, x := range rel.Assets {
		urls[x.Name] = x.URL
	}
	if urls[bin] == "" || urls[sums] == "" {
		return "", "", "", fmt.Errorf("%s %s: release lacks %s or %s", a.Repo, rel.Tag, bin, sums)
	}
	text, err := c.download(ctx, urls[sums])
	if err != nil {
		return "", "", "", err
	}
	want, err := ChecksumFor(text, bin)
	if err != nil {
		return "", "", "", fmt.Errorf("%s %s: %w", a.Repo, rel.Tag, err)
	}
	path = filepath.Join(cacheDir, "releases", a.Repo, rel.Tag, bin)
	if got, err := fileSHA256(path); err == nil && got == want {
		return path, rel.Tag, want, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", "", "", err
	}
	tmp := path + ".tmp"
	got, err := c.downloadTo(ctx, urls[bin], tmp)
	if err != nil {
		return "", "", "", err
	}
	if got != want {
		os.Remove(tmp)
		return "", "", "", fmt.Errorf("%s: checksum mismatch: got %s, want %s", bin, got, want)
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return "", "", "", err
	}
	defer func() { _ = os.Remove(tmp) }() // no-op after the rename succeeds; no partial binary left on failure
	if err := os.Rename(tmp, path); err != nil {
		return "", "", "", err
	}
	return path, rel.Tag, want, nil
}

// LatestTag returns the tag of repo's latest release.
func (c *Client) LatestTag(ctx context.Context, repo string) (string, error) {
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := c.api(ctx, http.MethodGet, "/repos/"+repo+"/releases/latest", nil, &rel); err != nil {
		return "", err
	}
	return rel.Tag, nil
}

// ChecksumFor finds name's SHA-256 in sha256sum-format text ("<hex>  <name>" per line).
// The name is the rest of the line after the hash and its separator (one optional space
// plus the binary-mode '*', or two spaces), so a name containing spaces round-trips;
// strings.Fields would split it. A generous line cap replaces Scanner's 64 KiB default,
// whose error was previously swallowed as "no checksum".
func ChecksumFor(text []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(text))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		hash, rest, ok := strings.Cut(line, " ")
		if !ok || len(hash) != sha256.Size*2 {
			continue
		}
		rest = strings.TrimPrefix(rest, " ")
		rest = strings.TrimPrefix(rest, "*")
		if rest != name {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		return strings.ToLower(hash), nil
	}
	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("checksum list: %w", err)
	}
	return "", fmt.Errorf("no checksum for %s", name)
}

// SHA256 returns the hex SHA-256 of b.
func SHA256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// AddDeployKey adds a write deploy key and returns its id. It needs admin rights on the repo.
func (c *Client) AddDeployKey(ctx context.Context, repo, title, pubkey string) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	body := map[string]any{"title": title, "key": pubkey, "read_only": false}
	if err := c.api(ctx, http.MethodPost, "/repos/"+repo+"/keys", body, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

// DeleteDeployKey removes a deploy key; one that is already gone counts as deleted.
func (c *Client) DeleteDeployKey(ctx context.Context, repo string, id int64) error {
	err := c.api(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/keys/%d", repo, id), nil, nil)
	if err != nil && strings.Contains(err.Error(), "404 Not Found") {
		return nil
	}
	return err
}
