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
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/execctx"
	"github.com/maci0/rvm-gauntlet/internal/retry"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
	"github.com/maci0/rvm-gauntlet/internal/version"
)

// apiBase is a var so tests can point the client at a local server.
var apiBase = "https://api.github.com"

// defaultHTTPClient is the process-wide client New and the zero-value
// fallbacks share, so one Transport pools connections for every API call
// and release download instead of a fresh http.Client per call (the
// zero-value fallbacks paid one allocation and one unreachable Transport
// idle set per request). assetClient copies it before setting
// CheckRedirect, so the shared value is never mutated.
var defaultHTTPClient = &http.Client{Timeout: httpTimeout, Transport: &http.Transport{MaxIdleConns: 4, MaxIdleConnsPerHost: 2, IdleConnTimeout: 90 * time.Second}}

const (
	// HostKey pins github.com's ed25519 SSH host key for the VM's deploy-key alias.
	HostKey = "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	// maxAssetBytes caps one release download; the binaries are tens of MB.
	maxAssetBytes = 512 << 20
	// maxSumsBytes caps a checksums file: one short line per asset, so this is generous.
	maxSumsBytes = 16 << 20
	httpTimeout  = 5 * time.Minute
	// tokenTimeout bounds the local `gh auth token` call.
	tokenTimeout = 30 * time.Second
)

// TokenCtx reads GH_TOKEN or GITHUB_TOKEN, else asks the gh CLI, which keeps its token in the
// system keyring where no API reaches it. Bounded by ctx.
func TokenCtx(ctx context.Context) (string, error) {
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if v := textbound.TrimEnvToken(os.Getenv(k)); v != "" {
			return v, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, tokenTimeout)
	defer cancel()
	var outBuf bytes.Buffer
	tokenW := textbound.NewBoundedWriter(&outBuf, 64<<10)
	tc := execctx.Command(ctx, "gh", "auth", "token")
	tc.Stdout = tokenW
	err := tc.Run()
	out := outBuf.Bytes()
	if err == nil {
		err = tokenW.Err()
	}
	if err != nil {
		return "", fmt.Errorf("no GitHub token: set GH_TOKEN or run gh auth login (gh auth token: %w)", err)
	}
	// Trim like the env branch above (TrimEnvToken), not TrimSpace: a
	// BOM/format-prefixed gh output would otherwise reach the
	// Authorization header verbatim and fail as a cryptic 401, while the
	// same token via GH_TOKEN works.
	tok := textbound.TrimEnvToken(string(out))
	if tok == "" {
		return "", errors.New("no GitHub token: set GH_TOKEN or run gh auth login")
	}
	return tok, nil
}

// Client is an authenticated GitHub API client.
type Client struct {
	token string
	http  *http.Client
	// attempts overrides the retry count for safe methods in tests; 0 uses retry.Network.
	attempts int
	// retryPolicy overrides the whole backoff policy in tests; nil uses
	// retry.Network. A test proving N attempts sets a millisecond Base
	// instead of burning Network's 2s+4s/... real waits.
	retryPolicy *retry.Policy
	// trustedHosts overrides the download allowlist; tests only, never set in production.
	trustedHosts map[string]bool
	// allowLoopback permits http loopback download URLs; tests only (httptest servers).
	// Production clients never set it, so a spoofed release cannot bounce downloads to
	// a local/metadata endpoint.
	allowLoopback bool
	// now supplies the wall clock for HTTP-date Retry-After parsing; nil uses
	// time.Now (production). A simulator fixes it (via cli.App.Now) so a
	// date-form hint derives a reproducible wait instead of the host clock.
	now func() time.Time
	// sleep waits between retries; nil uses retry's real timer. A simulator
	// sets it (via cli.App.Sleep) to step virtual time per attempt instead
	// of burning wall-clock backoff, so the attempt sequence replays
	// byte-for-byte regardless of host speed.
	sleep func(ctx context.Context, d time.Duration) error
}

// trustedParsedURL validates an already-parsed URL against c's allowlist:
// when trustedHosts is set the scheme is not checked (test seams serve
// http://127.0.0.1), otherwise safeParsedDownloadURL requires https on a
// known GitHub host. Parsing once here lets urlAllowed share one parse
// across every policy branch.
func (c *Client) trustedParsedURL(u *neturl.URL) error {
	if c.trustedHosts != nil {
		if !c.trustedHosts[u.Hostname()] {
			return fmt.Errorf("refusing download from untrusted host %q", u.Hostname())
		}
		return nil
	}
	return safeParsedDownloadURL(u)
}

// safeParsedDownloadURL requires an https URL on a trusted host, so a
// hostile or compromised API response cannot redirect the client at an
// internal or http endpoint.
func safeParsedDownloadURL(u *neturl.URL) error {
	if u.Scheme != "https" {
		return fmt.Errorf("refusing non-https download URL")
	}
	switch u.Hostname() {
	case "github.com", "api.github.com", "objects.githubusercontent.com", "githubusercontent.com":
	default:
		if !strings.HasSuffix(u.Hostname(), ".githubusercontent.com") {
			return fmt.Errorf("refusing download from untrusted host %q", u.Hostname())
		}
	}
	return nil
}

// New returns a client for token; an empty token makes anonymous calls (rate-limited to 60 an hour).
func New(token string) *Client {
	return &Client{token: token, http: defaultHTTPClient}
}

// WithNow sets the client clock for HTTP-date Retry-After parsing; nil
// keeps time.Now. Production wiring passes cli.App.Now so a simulated run
// derives every Retry-After wait from the one seeded instant. Returns c
// for chaining at construction sites.
func (c *Client) WithNow(now func() time.Time) *Client {
	c.now = now
	return c
}

func (c *Client) nowTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// WithSleep sets the retry wait; nil keeps retry's real timer. Production
// wiring passes cli.App.Sleep so a simulated run steps retry backoff on
// virtual time instead of host time. Returns c for chaining at
// construction sites.
func (c *Client) WithSleep(sleep func(ctx context.Context, d time.Duration) error) *Client {
	c.sleep = sleep
	return c
}

// policy returns the client's retry policy with its sleep seam applied.
// A test-set retryPolicy wins wholesale (attempts included); the sleep
// still comes from the client unless that policy carries its own.
func (c *Client) policy() retry.Policy {
	if c.retryPolicy != nil {
		p := *c.retryPolicy
		if p.Sleep == nil {
			p.Sleep = c.sleep
		}
		return p
	}
	p := retry.Network
	if c.attempts > 0 {
		p.Attempts = c.attempts
	}
	p.Sleep = c.sleep
	return p
}

// transient reports whether an HTTP status is worth retrying.
func transient(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

// statusError is a non-2xx API response. Callers match the numeric code
// (errors.As) instead of substring-matching the rendered status text, whose
// wording is the peer's, not ours.
type statusError struct {
	Method string
	Path   string
	Code   int
	Status string // e.g. "404 Not Found"
	Body   string // trimmed response body, already capped by the caller
	// Err is a body read/drain failure, when the snippet was cut short.
	Err error
}

func (e *statusError) Unwrap() error { return e.Err }

func (e *statusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("GitHub %s %s: %s: %s", e.Method, e.Path, e.Status, e.Body)
	}
	return fmt.Sprintf("GitHub %s %s: %s", e.Method, e.Path, e.Status)
}

func (c *Client) api(ctx context.Context, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	// Only safe methods retry: POST /keys creates a deploy key, and a retry after a lost
	// response (server created it, reply never arrived) would create a second key whose ID
	// is never recorded or deleted. Callers needing create-once reconcile by listing first.
	// DELETE /keys/{id} is the one exception: deleting by id is naturally
	// idempotent (a rerun finds the key gone, 404, which DeleteDeployKey
	// maps to success), so its transient failures retry like a GET instead
	// of stranding rm/rollback on the first 503 or lost response.
	// A test-set retryPolicy wins wholesale (attempts included) over the
	// attempts shorthand; policy() still applies the client's sleep seam.
	policy := c.policy()
	if method != http.MethodGet && method != http.MethodHead && !retrySafeDelete(method, path) {
		policy.Attempts = 1
	}
	return retry.Do(ctx, policy, func() error {
		// Fresh reader per attempt: a retry must not resend a drained body.
		req, err := http.NewRequestWithContext(ctx, method, apiBase+path, bytes.NewReader(payload))
		if err != nil {
			return retry.Permanent(err)
		}
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		// Pin the REST version so an unannounced server-side change cannot move
		// the contract under a released binary; request bodies are JSON.
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		var blocked atomic.Bool
		hc := c.apiClient(&blocked)
		resp, err := hc.Do(req)
		if err != nil {
			if blocked.Load() {
				return retry.Permanent(err)
			}
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			body, rerr := textbound.StatusSnippet(resp.Body)
			err := &statusError{Method: method, Path: path, Code: resp.StatusCode, Status: resp.Status, Body: body, Err: rerr}
			if transient(resp.StatusCode) {
				// Honor the server's Retry-After (429 rate limits, 503):
				// re-hitting at the fixed backoff ignores what it asked for.
				return retry.After(err, retry.ParseRetryAfter(resp.Header, c.nowTime()))
			}
			return retry.Permanent(err)
		}
		if out == nil {
			textbound.DrainBody(resp.Body) // unread body would close, not pool, this connection
			return nil
		}
		derr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
		textbound.DrainBody(resp.Body) // the capped decode stops early; drain the tail for reuse
		return derr
	})
}

// urlAllowed is the one download-URL policy: the production allowlist
// (safeParsedDownloadURL), or — tests only — a trustedHosts/loopback
// seam. Every entry point (initial URL, asset list, redirect hop) uses
// it, so the copies cannot drift: a host one path accepts and another
// refuses.
func (c *Client) urlAllowed(raw string) bool {
	// One parse per candidate, shared by every policy branch below.
	u, err := neturl.Parse(raw)
	if err != nil {
		return false
	}
	if safeParsedDownloadURL(u) == nil {
		return true
	}
	if c.trustedParsedURL(u) == nil {
		return true
	}
	return c.trustedDownloadURL(u)
}

// downloadStatusError mirrors api()'s statusError for an asset download: a
// non-200 gets the same coded error plus a capped body snippet, instead of a
// bare "GET url: status" that drops whatever the server said (and the numeric
// code callers match on). Path carries the full download URL.
func downloadStatusError(resp *http.Response, url string) error {
	body, rerr := textbound.StatusSnippet(resp.Body)
	return &statusError{Method: http.MethodGet, Path: url, Code: resp.StatusCode, Status: resp.Status, Body: body, Err: rerr}
}

// apiClient is c.http with redirects held to the initial host: api()
// carries the GitHub token, and a redirect to another host (or an
// https->http downgrade on the same host) must not carry it off-host or
// in cleartext, mirroring the stance downloadTo takes for its tokenless
// downloads. Tests point apiBase at a loopback server, whose same-host
// hops still pass. The shared default client is copied, never mutated;
// a test-set CheckRedirect on c.http still runs first. *blocked is set
// when a hop is rejected, so the caller fails permanently instead of
// retrying a refusal.
func (c *Client) apiClient(blocked *atomic.Bool) *http.Client {
	base := c.http
	if base == nil {
		base = defaultHTTPClient
	}
	hc := *base
	prev := base.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if prev != nil {
			if err := prev(req, via); err != nil {
				return err
			}
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		first := via[0].URL
		if req.URL.Host != first.Host {
			blocked.Store(true)
			return fmt.Errorf("refusing API redirect to different host %q", req.URL.Host)
		}
		if first.Scheme == "https" && req.URL.Scheme != "https" {
			blocked.Store(true)
			return fmt.Errorf("refusing API redirect downgrade to %q", req.URL.Scheme)
		}
		return nil
	}
	return &hc
}

// assetClient is c.http with redirects held to the same trust rules as the
// initial URL: the first URL passing the trust check must not chain to an
// untrusted host. *blocked is set when a hop is rejected, so the caller can
// fail permanently instead of retrying a refusal.
func (c *Client) assetClient(blocked *atomic.Bool) *http.Client {
	base := c.http
	if base == nil {
		base = defaultHTTPClient
	}
	hc := *base
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		raw := req.URL.String()
		if !c.urlAllowed(raw) {
			blocked.Store(true)
			return fmt.Errorf("refusing download redirect to untrusted URL %q", req.URL)
		}
		return nil
	}
	return &hc
}

func (c *Client) download(ctx context.Context, url string) ([]byte, error) {
	// Asset URLs come from the API response; only follow them to GitHub's own hosts, so a
	// compromised or spoofed release document cannot bounce the client (with no token attached)
	// to an arbitrary internal/metadata endpoint.
	if !c.urlAllowed(url) {
		return nil, retry.Permanent(fmt.Errorf("refusing download from untrusted URL %q", url))
	}
	var blocked atomic.Bool
	hc := c.assetClient(&blocked)
	var b []byte
	err := retry.Do(ctx, c.policy(), func() error {
		blocked.Store(false)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return retry.Permanent(err)
		}
		resp, err := hc.Do(req)
		if err != nil && blocked.Load() {
			return retry.Permanent(err)
		}
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err := downloadStatusError(resp, url)
			if transient(resp.StatusCode) {
				return retry.After(err, retry.ParseRetryAfter(resp.Header, c.nowTime()))
			}
			return retry.Permanent(err)
		}
		b, err = io.ReadAll(io.LimitReader(resp.Body, maxSumsBytes+1))
		textbound.DrainBody(resp.Body) // when the cap bit, the tail stays unread; drain it for reuse
		if err == nil && len(b) > maxSumsBytes {
			return retry.Permanent(fmt.Errorf("asset larger than %d bytes", maxSumsBytes))
		}
		return err
	})
	return b, err
}

// trustedDownloadURL reports whether url may be followed despite failing
// safeParsedDownloadURL: (tests only) http to loopback. Production https
// hosts are safeParsedDownloadURL's job; this method must not keep a
// second, drifting copy of that allowlist.
func (c *Client) trustedDownloadURL(u *neturl.URL) bool {
	return c.allowLoopback && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost")
}

// downloadTo streams a release binary to dst (a .tmp sibling the caller renames), hashing as it goes
// so the tens-of-MB payload never sits whole in memory. The byte cap is checked on what arrived:
// LimitReader alone would silently truncate an oversized body. Like download, it refuses
// non-HTTPS and untrusted-host URLs via urlAllowed before fetching.
func (c *Client) downloadTo(ctx context.Context, url, dst string) (string, error) {
	if !c.urlAllowed(url) {
		return "", retry.Permanent(fmt.Errorf("refusing download from untrusted URL %q", url))
	}
	var blocked atomic.Bool
	hc := c.assetClient(&blocked)
	var sum string
	err := retry.Do(ctx, c.policy(), func() error {
		blocked.Store(false)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return retry.Permanent(err)
		}
		// No Authorization header here: release assets are public, and the
		// header must never follow a redirect to a third-party host.
		resp, err := hc.Do(req)
		if err != nil && blocked.Load() {
			return retry.Permanent(err)
		}
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err := downloadStatusError(resp, url)
			if transient(resp.StatusCode) {
				return retry.After(err, retry.ParseRetryAfter(resp.Header, c.nowTime()))
			}
			return retry.Permanent(err)
		}
		// 0600 until verified (FetchLatest chmods 0755 before rename), and
		// no group/other read on a partially written binary.
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return retry.Permanent(err)
		}
		if fi, serr := f.Stat(); serr != nil || !fi.Mode().IsRegular() {
			destErr := fmt.Errorf("download destination %s is not a regular file", textbound.DisplayPath(dst))
			return retry.Permanent(errors.Join(destErr, serr, f.Close()))
		}
		if cerr := f.Chmod(0o600); cerr != nil {
			return retry.Permanent(errors.Join(cerr, f.Close()))
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxAssetBytes+1))
		if err == nil && n > maxAssetBytes {
			err = retry.Permanent(fmt.Errorf("download exceeds %d bytes", maxAssetBytes))
		}
		// Flush before the caller renames this temp over the cache path:
		// a power loss between rename and writeback must not leave a
		// zero-filled/short binary at the published cache path (which
		// FetchLatest would then re-verify and re-download — wasteful,
		// not corrupt — but the verified bytes should be durable before
		// they are acked as the cache copy, matching session/update).
		if err == nil {
			err = f.Sync()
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

// FileSHA256 hashes a file by streaming it, not by loading it whole.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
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

// Release is the subset of a GitHub release document FetchLatest needs:
// the tag and the download URL of every asset.
type Release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// latestRelease fetches and validates the latest release document for
// repo. The tag contract (present, plain release tag) is FetchLatest's:
// a traversal tag must be rejected on every path that joins it into a
// cache path or logs/compares it (update).
// repoEscaped returns owner/name as two escaped URL path segments, or an
// error for anything that is not exactly one slash joining two non-empty
// segments free of traversal, controls and URL-structural characters.
// Every /repos/ path is built from it: a repo string carrying ../, ?,
// #, %2f or a newline must fail closed here instead of escaping the
// intended GitHub endpoint (or smuggling a query) via concatenation.
func repoEscaped(repo string) (string, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") ||
		owner == "." || owner == ".." || name == "." || name == ".." {
		return "", fmt.Errorf("invalid repo %q", repo)
	}
	for _, seg := range [2]string{owner, name} {
		for _, r := range seg {
			ok := 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' ||
				r == '.' || r == '_' || r == '-'
			if !ok {
				return "", fmt.Errorf("invalid repo %q", repo)
			}
		}
	}
	return neturl.PathEscape(owner) + "/" + neturl.PathEscape(name), nil
}

func (c *Client) latestRelease(ctx context.Context, repo string) (Release, error) {
	esc, err := repoEscaped(repo)
	if err != nil {
		return Release{}, err
	}
	var rel Release
	if err := c.api(ctx, http.MethodGet, "/repos/"+esc+"/releases/latest", nil, &rel); err != nil {
		return Release{}, err
	}
	if rel.Tag == "" {
		return Release{}, fmt.Errorf("%s: release response has no tag_name", repo)
	}
	if !validReleaseTag(rel.Tag) {
		return Release{}, fmt.Errorf("%s: bad release tag %q", repo, rel.Tag)
	}
	return rel, nil
}

// LatestRelease returns the latest release document for repo. Callers
// that both check the tag and then download (update) share this one
// fetch via FetchRelease, instead of paying releases/latest twice and
// racing two documents.
func (c *Client) LatestRelease(ctx context.Context, repo string) (Release, error) {
	return c.latestRelease(ctx, repo)
}

// FetchLatest downloads a's binary from the repo's latest release into cacheDir, verified against the
// release's checksum file, and returns its path, tag and SHA-256. A cached copy is re-verified.
func (c *Client) FetchLatest(ctx context.Context, a Asset, cacheDir string) (path, tag, sum string, err error) {
	rel, err := c.latestRelease(ctx, a.Repo)
	if err != nil {
		return "", "", "", err
	}
	return c.fetchRelease(ctx, a, cacheDir, rel)
}

// FetchRelease is FetchLatest over an already-fetched release document:
// the asset URLs and tag come from rel, not a second releases/latest
// fetch. rel must come from LatestRelease for a.Repo (its tag is
// re-validated here, so a stale or mismatched document still fails the
// same tag checks).
func (c *Client) FetchRelease(ctx context.Context, a Asset, cacheDir string, rel Release) (path, tag, sum string, err error) {
	return c.fetchRelease(ctx, a, cacheDir, rel)
}

func (c *Client) fetchRelease(ctx context.Context, a Asset, cacheDir string, rel Release) (path, tag, sum string, err error) {
	if rel.Tag == "" {
		return "", "", "", fmt.Errorf("%s: release response has no tag_name", a.Repo)
	}
	if !validReleaseTag(rel.Tag) {
		return "", "", "", fmt.Errorf("%s: bad release tag %q", a.Repo, rel.Tag)
	}
	bin, sums := a.Binary(rel.Tag), a.Checksums(rel.Tag)
	urls := map[string]string{}
	for _, x := range rel.Assets {
		// Only the two assets this fetch downloads are ever followed; an
		// unrelated asset on some other host must not fail an otherwise
		// usable release. download/downloadTo re-check the URLs they use.
		if x.Name != bin && x.Name != sums {
			continue
		}
		if !c.urlAllowed(x.URL) {
			return "", "", "", fmt.Errorf("refusing download from untrusted URL %q", x.URL)
		}
		urls[x.Name] = x.URL
	}
	if urls[bin] == "" || urls[sums] == "" {
		return "", "", "", fmt.Errorf("%s %s: release lacks %s or %s", a.Repo, rel.Tag, bin, sums)
	}
	text, err := c.download(ctx, urls[sums])
	if err != nil {
		return "", "", "", err
	}
	want, err := checksumFor(text, bin)
	if err != nil {
		return "", "", "", fmt.Errorf("%s %s: %w", a.Repo, rel.Tag, err)
	}
	path = filepath.Join(cacheDir, "releases", a.Repo, rel.Tag, bin)
	if got, err := FileSHA256(path); err == nil && got == want {
		pruneReleaseCache(filepath.Join(cacheDir, "releases", a.Repo), rel.Tag)
		return path, rel.Tag, want, nil
	}
	// 0700 like the session store: the tree holds the binaries update and
	// launch execute, so no other local user gets even a listing of it.
	// MkdirAll applies the mode (subject to umask) to every level it creates.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", "", "", err
	}
	// Unique temp name: a fixed path+".tmp" lets two concurrent downloads (double-launched
	// rvm-gauntlet, or update racing a launch) interleave write/rename and one process
	// delete or rename the other's file mid-write. Rename over the destination is atomic,
	// so running FetchLatest twice converges on the same verified file.
	// Sweep partials stranded by a killed download (the deferred Remove
	// below never ran); each is up to a whole release binary.
	textbound.PruneStaleTemps(filepath.Dir(path), ".download-*", textbound.StaleTempMaxAge)
	tmpF, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return "", "", "", err
	}
	tmp := tmpF.Name()
	defer func() { _ = os.Remove(tmp) }() // no-op after the rename succeeds; no partial binary left on failure
	// downloadTo (re)creates dst itself, so release the CreateTemp handle first; the
	// unique name guarantees no other download can claim this path in between.
	if err := tmpF.Close(); err != nil {
		return "", "", "", err
	}
	got, err := c.downloadTo(ctx, urls[bin], tmp)
	if err != nil {
		return "", "", "", err
	}
	if got != want {
		return "", "", "", fmt.Errorf("%s: checksum mismatch: got %s, want %s", bin, got, want)
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", "", "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", "", "", err
	}
	// Directory sync: the file bytes were fsynced in downloadTo; this
	// makes the rename itself durable. A sync failure leaves a verified
	// file whose rename a power loss may roll back — callers ack this
	// path as the cache copy (launch uploads it by checksum), so the
	// failure must surface, not be discarded. Prune only after the sync
	// succeeds: a failed sync keeps every cached tag for the retry.
	if err := textbound.SyncDir(filepath.Dir(path)); err != nil {
		return "", "", "", err
	}
	pruneReleaseCache(filepath.Join(cacheDir, "releases", a.Repo), rel.Tag)
	return path, rel.Tag, want, nil
}

// keepCacheTags bounds retained release tags per repo (current tag plus the
// newest other, so a reader of the previous release still finds its binary).
const keepCacheTags = 2

// pruneReleaseCache removes all but the keepCacheTags newest version dirs
// under repoDir (by version; keep is the just-fetched tag, always retained).
// Ordering is by tag version, not dir mtime: mtime is wall-clock state a
// backup restore, `touch`, or clock step can move arbitrarily, which
// would prune the newest other release and keep a stale one. Tags that
// do not parse as versions sort below parseable ones, by name.
// Without it every release tag — each holding a verified binary — accumulates
// in the cache for the machine's lifetime. Best-effort: a failed removal
// (concurrent reader, permissions) only delays pruning to the next fetch;
// a failed prune never fails the fetch.
func pruneReleaseCache(repoDir, keep string) {
	ents, err := os.ReadDir(repoDir)
	if err != nil {
		return
	}
	type versionDir struct {
		name  string
		parts []int64
		ok    bool
	}
	var vers []versionDir
	for _, e := range ents {
		if e.IsDir() {
			// Reclaim stranded download temps inside each tag dir: a kill
			// mid-download strands its .download-* temp (the deferred
			// Remove never runs), holding a partial binary as large as
			// the asset cap, one per interrupted fetch, forever. Prune
			// runs after every successful fetch, so the next launch or
			// update reclaims them — but only past StaleTempMaxAge, like
			// every other temp sweep: a concurrent in-flight download's
			// temp has this same shape, and unlinking its name lets its
			// fd keep writing the unlinked inode while its rename then
			// fails (that fetch errors rather than publishing torn
			// bytes). A genuinely hung download is reclaimed one hour
			// after its last write, which bounds the waste the same way.
			textbound.PruneStaleTemps(filepath.Join(repoDir, e.Name()), ".download-*", textbound.StaleTempMaxAge)
			p, ok := version.Parse(e.Name())
			vers = append(vers, versionDir{name: e.Name(), parts: p, ok: ok})
		}
	}
	if len(vers) <= keepCacheTags {
		return
	}
	// Newest version first; keep is always retained in addition to the newest
	// keepCacheTags-1 others, so a reader of the previous release still
	// finds its binary. Ties break by name for a stable order. Tags are
	// parsed once here, so a sort comparison never re-parses both sides.
	slices.SortFunc(vers, func(a, b versionDir) int {
		if c := version.Compare(b.parts, b.ok, a.parts, a.ok); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	othersKept := 0
	for _, v := range vers {
		if v.name == keep {
			continue
		}
		if othersKept < keepCacheTags-1 {
			othersKept++
			continue
		}
		_ = os.RemoveAll(filepath.Join(repoDir, v.name))
	}
}

// validReleaseTag reports whether tag is safe as one path component under
// the release cache (and inside derived asset names). The tag comes from
// the API document, not the operator: "../evil" or "/abs" would otherwise
// escape cacheDir via filepath.Join in FetchLatest, and controls or
// separators would forge asset names. Accept a plain token, never
// leading dot/dash and never "..".
func validReleaseTag(tag string) bool {
	if tag == "" || len(tag) > 64 {
		return false
	}
	for i, r := range tag {
		ok := 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '.' || r == '_' || r == '-'
		if !ok {
			return false
		}
		if i == 0 && (r == '.' || r == '-') {
			return false
		}
	}
	return !strings.Contains(tag, "..")
}

// checksumFor finds name's SHA-256 in sha256sum-format text ("<hex>  <name>" per line).
// The name is the rest of the line after the hash and its separator (one optional space
// plus the binary-mode '*', or two spaces), so a name containing spaces round-trips;
// strings.Fields would split it. A generous line cap replaces Scanner's 64 KiB default,
// whose error would otherwise read as "no checksum".
//
// Comparison is NFC-normalized on both sides: a checksums file produced on
// macOS carries NFD names while the asset name derived here is NFC (or
// vice versa), and byte equality would report "no checksum" for a file
// that lists it. Asset names here are ASCII (tag-derived), but the same
// helper serves any caller-supplied name.
func checksumFor(text []byte, name string) (string, error) {
	text = bytes.TrimPrefix(text, []byte{0xef, 0xbb, 0xbf})
	want := norm.NFC.String(name)
	sc := bufio.NewScanner(bytes.NewReader(text))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		// Split at the first Unicode space, not an ASCII one: a
		// checksums file round-tripped through a Windows editor or
		// clipboard can carry NBSP/U+2003 separators, which an
		// ASCII-space search misses entirely ("no checksum"). The
		// separator is leading-field whitespace; the name (rest) is
		// then trimmed of spaces and one binary-mode '*'.
		i := strings.IndexFunc(line, unicode.IsSpace)
		if i < 0 {
			continue
		}
		hash, rest := line[:i], strings.TrimLeftFunc(line[i:], unicode.IsSpace)
		if len(hash) != sha256.Size*2 {
			continue
		}
		rest = strings.TrimPrefix(rest, "*")
		if norm.NFC.String(rest) != want {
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

// sameDeployKey reports whether a listed key is the one this operation means: same title
// and same key material (title NFC-normalized, key reduced to type+blob by the caller,
// so scanning a page list pays that normalization once, not per key). Title alone is
// not a dedup token (a user can create another key with the same title); the key
// string is what makes re-running AddDeployKey converge.
func sameDeployKey(titleNFC, keyMaterial string, k deployKey) bool {
	return norm.NFC.String(k.Title) == titleNFC && deployKeyMaterial(k.Key) == keyMaterial
}

func deployKeyMaterial(key string) string {
	f := strings.Fields(key)
	if len(f) >= 2 {
		return f[0] + " " + f[1]
	}
	return strings.TrimSpace(key)
}

type deployKey struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Key   string `json:"key"`
}

// deployKeyPageSize is the page size listDeployKeys requests; a page
// shorter than it is the last page.
const deployKeyPageSize = 100

// deployKeyMaxPages bounds listDeployKeys: 100 pages cover 10k keys, far
// past any real repo, while keeping a malformed/hostile list finite.
const deployKeyMaxPages = 100

// listDeployKeys returns every deploy key in repo (title/pubkey unfiltered),
// paging per_page=100 and failing when the list runs past
// deployKeyMaxPages. The final short page — including a full last page
// followed by an empty one — ends the scan without error; only a
// (deployKeyMaxPages+1)th page of a full run reports overflow, so a repo
// with exactly deployKeyMaxPages*deployKeyPageSize keys lists cleanly.
// match, when non-nil, is consulted per page: a true return stops the
// scan (the page is still appended) so a caller hunting one key does
// not page through every remaining key on the repo.
func (c *Client) listDeployKeys(ctx context.Context, esc, repo string, match func(deployKey) bool) ([]deployKey, error) {
	var all []deployKey
	for page := 1; page <= deployKeyMaxPages; page++ {
		var keys []deployKey
		path := fmt.Sprintf("/repos/%s/keys?per_page=%d&page=%d", esc, deployKeyPageSize, page)
		if err := c.api(ctx, http.MethodGet, path, nil, &keys); err != nil {
			return nil, err
		}
		all = append(all, keys...)
		if match != nil {
			for _, k := range keys {
				if match(k) {
					return all, nil
				}
			}
		}
		if len(keys) < deployKeyPageSize {
			return all, nil
		}
	}
	// Every allowed page came back full: one more page would prove the
	// list runs past the bound. Peek it (page max+1) so exactly max full
	// pages followed by an empty page is not falsely reported overflow.
	var keys []deployKey
	path := fmt.Sprintf("/repos/%s/keys?per_page=%d&page=%d", esc, deployKeyPageSize, deployKeyMaxPages+1)
	if err := c.api(ctx, http.MethodGet, path, nil, &keys); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return all, nil
	}
	return nil, fmt.Errorf("deploy key list for %s exceeds %d pages", repo, deployKeyMaxPages)
}

// FindDeployKey lists the repo's deploy keys (all pages) and returns the id of the one
// matching title+key, or 0 when none does. Callers reconciling a lost-response create
// (see AddDeployKey) adopt the key the first attempt created instead of leaking it.
func (c *Client) FindDeployKey(ctx context.Context, repo, title, pubkey string) (int64, error) {
	esc, err := repoEscaped(repo)
	if err != nil {
		return 0, err
	}
	titleNFC, keyMaterial := norm.NFC.String(title), deployKeyMaterial(pubkey)
	// Early exit on the matching page: a repo whose key sits on page 1
	// must not pay a round trip per remaining page.
	keys, err := c.listDeployKeys(ctx, esc, repo, func(k deployKey) bool {
		return sameDeployKey(titleNFC, keyMaterial, k)
	})
	if err != nil {
		return 0, err
	}
	for _, k := range keys {
		if sameDeployKey(titleNFC, keyMaterial, k) {
			return k.ID, nil
		}
	}
	return 0, nil
}

// AddDeployKey adds a write deploy key and returns its id. It needs admin rights on the repo.
//
// Idempotent for one logical operation: the caller generates pubkey once per session and
// re-calling with the same (title, pubkey) returns the existing key's id instead of creating
// a second write key. That covers the lost-response case — POST succeeded server-side, reply
// never arrived — where the caller retries the whole launch step: the retry adopts the key
// the first attempt created (so rm/rollback deletes exactly that key) instead of POSTing
// again. The POST itself is never retried (see api); a 422 "already exists" from a racing
// create is reconciled the same way.
func (c *Client) AddDeployKey(ctx context.Context, repo, title, pubkey string) (int64, error) {
	if id, err := c.FindDeployKey(ctx, repo, title, pubkey); err != nil {
		return 0, err
	} else if id != 0 {
		return id, nil
	}
	var out struct {
		ID int64 `json:"id"`
	}
	esc, err := repoEscaped(repo)
	if err != nil {
		return 0, err
	}
	body := map[string]any{"title": title, "key": pubkey, "read_only": false}
	err = c.api(ctx, http.MethodPost, "/repos/"+esc+"/keys", body, &out)
	if err == nil {
		return out.ID, nil
	}
	// A concurrent/previous attempt may have created exactly this key between the list and
	// the POST (GitHub answers 422), or the POST landed but its response was lost and a
	// caller-level retry re-enters here only to find it via the list above. Reconcile once.
	if id, ferr := c.FindDeployKey(ctx, repo, title, pubkey); ferr == nil && id != 0 {
		return id, nil
	}
	return 0, err
}

// retrySafeDelete reports whether the DELETE at path may be retried after a
// transient failure: only a deploy-key delete, whose rerun converges on
// the same deleted state (404 once gone). Every other non-GET/HEAD call
// stays single-attempt.
func retrySafeDelete(method, path string) bool {
	return method == http.MethodDelete && strings.HasPrefix(path, "/repos/") && strings.Contains(path, "/keys/")
}

// DeleteDeployKeysByTitle deletes every deploy key in repo carrying exactly
// title (NFC-normalized), returning how many were deleted. It closes the
// crash window between a create succeeding on GitHub and its ID being
// recorded locally: the key exists, the session never learns its ID, and
// delete-by-ID can never name it. Matching by the session's unique title
// ("rvm-gauntlet <id>") sweeps any such orphan; a rerun after a partial
// sweep finds none left, so it converges on "no key with this title".
// IDs vanishing mid-sweep count as deleted (404).
func (c *Client) DeleteDeployKeysByTitle(ctx context.Context, repo, title string) (int, error) {
	esc, err := repoEscaped(repo)
	if err != nil {
		return 0, err
	}
	titleNFC := norm.NFC.String(title)
	keys, err := c.listDeployKeys(ctx, esc, repo, nil)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for _, k := range keys {
		if norm.NFC.String(k.Title) == titleNFC {
			ids = append(ids, k.ID)
		}
	}
	n := 0
	for _, id := range ids {
		if err := c.DeleteDeployKey(ctx, repo, id); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// DeleteDeployKey removes a deploy key; one that is already gone counts as deleted.
func (c *Client) DeleteDeployKey(ctx context.Context, repo string, id int64) error {
	esc, err := repoEscaped(repo)
	if err != nil {
		return err
	}
	err = c.api(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/keys/%d", esc, id), nil, nil)
	var se *statusError
	if errors.As(err, &se) && se.Code == http.StatusNotFound {
		return nil
	}
	return err
}
