package backend

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
)

var grokEnvMarkCounter atomic.Uint64

// grokEnvMark returns a whitespace-only nonce line, new on every call: a
// process counter plus random bytes. Grok drops a write whose text matches
// an earlier version, so the boot terminal would never deploy; a wall-clock
// stamp repeats after a backward clock step or a fixed simulator App.Now.
// The counter repeats across processes (each starts at 1), so the random
// half is read until full; on persistent rand failure the counter still
// guarantees in-process novelty.
func grokEnvMark() string {
	var b [8]byte
	for filled := 0; filled < len(b); {
		n, err := rand.Read(b[filled:])
		filled += n
		if err != nil {
			break
		}
	}
	return markLine(grokEnvMarkCounter.Add(1), b)
}

// markLine renders a counter and 8 random bytes as whitespace: a space per
// clear bit, a tab per set bit. Fields are fixed width (64+32+32 bits), so a
// field's leading zeros cannot shift bits into the next one: distinct inputs
// never render the same line, and Grok cannot drop the write as a repeat.
func markLine(n uint64, b [8]byte) string {
	var out [128]byte
	fields := [3]struct {
		v     uint64
		width int
	}{
		{n, 64},
		{uint64(binary.BigEndian.Uint32(b[:4])), 32},
		{uint64(binary.BigEndian.Uint32(b[4:])), 32},
	}
	i := 0
	for _, f := range fields {
		for bit := f.width - 1; bit >= 0; bit-- {
			if f.v>>uint(bit)&1 == 1 {
				out[i] = '\t'
			} else {
				out[i] = ' '
			}
			i++
		}
	}
	return string(out[:])
}

const (
	// bootTerminal names the terminal sortie adds to a repo's Grok environment. Grok runs every
	// environment terminal when a VM boots, before the agent acts, so tailcat starts and posts its
	// address without the agent's help.
	bootTerminal = "sortie-tailcat"
	// bootStart is the no-op start command added for the boot terminal; the comment marks it as
	// sortie's, so a restore after a crashed launch removes it too.
	bootStart = "true # sortie"
	// grokEnvTimeout bounds restoring the environment after the launch context ended.
	grokEnvTimeout = time.Minute
)

// grokEnvLockTarget names the per-repo trust-lock target serializing a Grok
// personal environment read-modify-write across concurrent launches, in the
// cache dir beside the per-session agy log; the lock file (target plus .lock)
// is removed on release. The repo reaches the name only as a hash, so no path component
// can be smuggled in.
func grokEnvLockTarget(repo string) (string, error) {
	d, err := sortieCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(d, "sortie", "agy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("grok env lock dir %s: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
	}
	sum := sha256.Sum256([]byte(repo))
	return filepath.Join(dir, "grok-env-"+hex.EncodeToString(sum[:8])), nil
}

// acquireGrokEnvLock serializes one repo's environment deploy/restore;
// the caller re-reads the environment inside it.
func acquireGrokEnvLock(repo string) (*trustLock, error) {
	target, err := grokEnvLockTarget(repo)
	if err != nil {
		return nil, err
	}
	return acquireTrustLock(target)
}

// bootTailcat puts this session's tailcat block into the repo's personal Grok environment as a boot
// terminal, so the VM the next launch creates starts tailcat on its own. The returned restore puts
// the environment back as it was; call it once the address is in (the VM has booted) or the launch
// failed. The agent's step 1 stays as the fallback when the environment does not apply (a team
// environment, an older grok).
func bootTailcat(ctx context.Context, s *session.Session, env Env) (restore func(), err error) {
	block, err := tailcatBlock(env.Rendezvous, s.Topic, env.PubKey)
	if err != nil {
		return nil, err
	}
	// Grok types a terminal's command into a shell after one round of shell expansion, which empties
	// every $variable in the block; base64 has no character a shell expands.
	command := "echo " + base64.StdEncoding.EncodeToString([]byte(holdScript(s.Topic))) + " | base64 -d > " + holdPath(s.Topic) +
		" && echo " + base64.StdEncoding.EncodeToString([]byte(block)) + " | base64 -d | bash"
	repo := "github.com/" + s.Repo
	// Serialize the read-modify-write: unlocked, two launches for one repo
	// read the same original and each deploys over the other's terminal.
	// The restore re-reads under the same lock (restoreGrokEnv) instead of
	// replaying this snapshot.
	lock, lerr := acquireGrokEnvLock(repo)
	if lerr != nil {
		return nil, fmt.Errorf("lock the Grok environment of %s: %w", repo, lerr)
	}
	lctx, cancel := lock.bound(ctx)
	defer cancel()
	original, err := grokEnvJSON(lctx, repo)
	if err != nil {
		lock.release()
		return nil, err
	}
	withBoot, err := withBootTerminal(original, command)
	if err != nil {
		lock.release()
		return nil, err
	}
	if err := deployGrokEnvFrom(lctx, repo, withBoot, original); err != nil {
		lock.release()
		return nil, err
	}
	lock.release()
	return func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grokEnvTimeout)
		defer cancel()
		if rerr := restoreGrokEnv(rctx, repo, command); rerr != nil && env.Log != nil {
			fmt.Fprintf(env.Log, "warning: could not restore the Grok environment of %s (it still starts tailcat on boot; rerun a launch to clean it): %s\n", repo, textbound.SingleLine(textbound.RedactHome(rerr.Error())))
		}
	}, nil
}

// restoreGrokEnv removes the boot terminal only if its command is still
// command (compare-and-strip, re-read under the per-repo lock). One a peer
// launch replaced is left for that peer's restore; a crashed launch's is
// replaced by the next launch's deploy and stripped by its restore. An
// empty command strips whatever boot terminal is there (a peer's included).
func restoreGrokEnv(ctx context.Context, repo, command string) error {
	lock, err := acquireGrokEnvLock(repo)
	if err != nil {
		return fmt.Errorf("lock the Grok environment of %s: %w", repo, err)
	}
	defer lock.release()
	ctx, cancel := lock.bound(ctx)
	defer cancel()
	current, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return err
	}
	if got := bootEnvCommand(current); got == "" || command != "" && got != command {
		return nil
	}
	back, err := withBootTerminal(current, "")
	if err != nil {
		return err
	}
	return deployGrokEnvFrom(ctx, repo, back, current)
}

// bootEnvCommand is restoreGrokEnv's read of the stored document: the
// boot terminal's command under it, "" when absent or unreadable.
// toolchainsMark ends the install command sortie writes, so a later write replaces only its own.
const toolchainsMark = " # sortie toolchains"

// toolchainsInstall is the environment's install command: remote.Toolchains, inline as base64 so it
// needs no file in the repository.
func toolchainsInstall() string {
	return prefetchCmd() + "; echo " + base64.StdEncoding.EncodeToString(remote.Toolchains()) + " | base64 -d | bash" + toolchainsMark
}

func bootEnvCommand(envJSON string) string {
	var obj struct {
		Terminals []map[string]string `json:"terminals"`
	}
	if err := json.Unmarshal([]byte(envJSON), &obj); err != nil {
		return ""
	}
	for _, term := range obj.Terminals {
		if term["name"] == bootTerminal {
			return term["command"]
		}
	}
	return ""
}

// withBootTerminal returns envJSON with the boot terminal set to command, or removed when command is
// empty. Other keys and terminals are kept.
func withBootTerminal(envJSON, command string) (string, error) {
	var obj map[string]json.RawMessage
	if strings.TrimSpace(envJSON) != "" {
		if err := json.Unmarshal([]byte(envJSON), &obj); err != nil {
			return "", fmt.Errorf("environment.json is not a JSON object: %w", err)
		}
	}
	if obj == nil {
		obj = map[string]json.RawMessage{}
	}
	var terms []map[string]json.RawMessage
	if raw, ok := obj["terminals"]; ok {
		if err := json.Unmarshal(raw, &terms); err != nil {
			return "", fmt.Errorf("environment.json terminals is not a list of objects: %w", err)
		}
	}
	kept := make([]map[string]json.RawMessage, 0, len(terms)+1)
	for _, t := range terms {
		var name string
		if json.Unmarshal(t["name"], &name) == nil && name == bootTerminal {
			continue
		}
		kept = append(kept, t)
	}
	if command != "" {
		// The install command stays after restore: Builds run it, so later VMs boot with the
		// toolchains. One the user set (no sortie mark) is theirs and kept.
		var install string
		if raw, ok := obj["install"]; !ok || json.Unmarshal(raw, &install) == nil && strings.HasSuffix(install, toolchainsMark) {
			obj["install"], _ = json.Marshal(toolchainsInstall())
		}
		name, _ := json.Marshal(bootTerminal)
		cmd, _ := json.Marshal(command)
		kept = append(kept, map[string]json.RawMessage{"name": name, "command": cmd})
		// Grok starts no terminal unless the environment also has a start command.
		if _, ok := obj["start"]; !ok {
			obj["start"], _ = json.Marshal(bootStart)
		}
	} else if start, ok := obj["start"]; ok {
		var s string
		if json.Unmarshal(start, &s) == nil && s == bootStart {
			delete(obj, "start")
		}
	}
	// Always written, [] included: grok env deploy reports "saved" for {} yet leaves the old
	// environment in place.
	raw, err := json.Marshal(kept)
	if err != nil {
		return "", err
	}
	obj["terminals"] = raw
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out) + "\n", nil
}

// grokEnvJSON returns the environment.json of the repo's personal Grok environment, "" when it has
// none.
func grokEnvJSON(ctx context.Context, repo string) (string, error) {
	var res struct {
		EnvironmentJSON string `json:"environmentJson"`
	}
	if err := rpc(ctx, "GetPersonalEnvironmentJson", map[string]string{"repoUrl": repo}, &res); err != nil {
		return "", fmt.Errorf("read the Grok environment of %s: %w", repo, err)
	}
	return res.EnvironmentJSON, nil
}

// deployOneGrokEnv is deployGrokEnvFrom's write+readback, split so the caller
// can skip it when the JSON value is unchanged (Grok drops such a write anyway).
func deployOneGrokEnv(ctx context.Context, repo, envJSON string) error {
	envJSON = strings.TrimRight(envJSON, "\n") + "\n" + grokEnvMark() + "\n"
	if err := rpc(ctx, "SetPersonalEnvironmentJson", map[string]string{"repoUrl": repo, "environmentJson": envJSON}, nil); err != nil {
		return fmt.Errorf("write the Grok environment of %s: %w", repo, err)
	}
	got, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return err
	}
	// Compare JSON values, not text: the server may reformat its copy
	// (whitespace, key order, \uXXXX escapes for non-ASCII).
	if !sameJSON(got, envJSON) {
		return fmt.Errorf("the Grok environment of %s did not take the write", repo)
	}
	return nil
}

// deployGrokEnvFrom writes envJSON as repo's personal environment unless it equals current,
// which both callers (bootTailcat, restoreGrokEnv) read under the per-repo lock this deploy
// runs under. Grok acknowledges, then skips, a write whose text matches an earlier version,
// so deployOneGrokEnv adds a whitespace nonce (grokEnvMark) to every write.
func deployGrokEnvFrom(ctx context.Context, repo, envJSON, current string) error {
	if sameJSON(current, envJSON) || (strings.TrimSpace(current) == "" && strings.TrimSpace(envJSON) == "") {
		return nil
	}
	return deployOneGrokEnv(ctx, repo, envJSON)
}

// sameJSON reports whether a and b hold equal JSON values, whatever their formatting.
// Each side must be exactly one JSON document ("{} garbage" is not "{}").
// Numbers compare via UseNumber in normalized decimal form
// (normalizeJSONNumber), cheap and exact even for a hostile document:
// float64 equates distinct integers past 2^53 (9007199254740993 ==
// 9007199254740992), skipping a changed environment's write, and big.Rat
// materializes 10^exp (1e10000000 != itself, after seconds of work).
func sameJSON(a, b string) bool {
	va, oka := decodeJSONValue(a)
	vb, okb := decodeJSONValue(b)
	return oka && okb && jsonValuesEqual(va, vb)
}

func decodeJSONValue(s string) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, false
	}
	return v, true
}

func jsonValuesEqual(a, b any) bool {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, x := range av {
			y, ok := bv[k]
			if !ok || !jsonValuesEqual(x, y) {
				return false
			}
		}
		return true
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !jsonValuesEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case json.Number:
		bv, ok := b.(json.Number)
		if !ok {
			return false
		}
		ka, oka := normalizeJSONNumber(string(av))
		kb, okb := normalizeJSONNumber(string(bv))
		return oka && okb && ka == kb
	default:
		return a == b
	}
}

// downloadCache is where the Build keeps the tailcat and Tailscale tarballs; the bootstrap copies
// them from there and still checks their SHA-256, so a stale or tampered file is refetched.
const downloadCache = `"$HOME/.cache/sortie"`

func tailcatURL() string {
	return "https://github.com/tailscale/tailcat/releases/download/v" + tailcatVersion + "/tailcat_" + tailcatVersion + "_linux_amd64.tar.gz"
}

func tailscaleURL() string {
	return "https://pkgs.tailscale.com/stable/tailscale_" + tailscaleVersion + "_amd64.tgz"
}

// fetchCmd copies the cached tarball for url to dst, else downloads it.
func fetchCmd(url, dst string) string {
	return `{ cp ` + downloadCache + `/` + path.Base(url) + ` ` + dst + ` 2>/dev/null || curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 120 -o ` + dst + ` ` + url + `; }`
}

// prefetchCmd fills downloadCache during a Build. A failure only costs the boot a download.
func prefetchCmd() string {
	dl := func(url string) string {
		return `curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 120 -o ` + downloadCache + `/` + path.Base(url) + ` ` + url
	}
	return `{ mkdir -p ` + downloadCache + ` && ` + dl(tailcatURL()) + ` && ` + dl(tailscaleURL()) + `; } || true`
}
