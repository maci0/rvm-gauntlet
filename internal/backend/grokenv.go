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
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

var grokEnvMarkCounter atomic.Uint64

// grokEnvMark returns a whitespace-only nonce line whose text is new on
// every call: a process counter plus random bytes. A wall-clock stamp
// (the old UnixNano binary mark) repeats after a backward clock step or
// a replayed fixed App.Now (simulator), and Grok drops a write whose
// text matches an earlier version — the boot terminal never deploys.
// The counter alone repeats across processes (every launch starts at
// 1), so the random half must actually fill: loop until it does; on a
// persistent rand failure the counter alone still guarantees
// in-process novelty — never a discarded short read as random.
func grokEnvMark() string {
	var b [8]byte
	for filled := 0; filled < len(b); {
		n, err := rand.Read(b[filled:])
		filled += n
		if err != nil {
			break
		}
	}
	n := grokEnvMarkCounter.Add(1)
	bits := strconv.FormatUint(n, 2) +
		strconv.FormatUint(uint64(binary.BigEndian.Uint32(b[:4])), 2) +
		strconv.FormatUint(uint64(binary.BigEndian.Uint32(b[4:])), 2)
	return strings.NewReplacer("0", " ", "1", "\t").Replace(bits)
}

const (
	// bootTerminal names the terminal rvm-gauntlet adds to a repo's Grok environment. Grok runs every
	// environment terminal when a VM boots, before the agent acts, so tailcat starts and posts its
	// address without the agent's help.
	bootTerminal = "rvm-gauntlet-tailcat"
	// bootStart is the no-op start command added for the boot terminal; the comment marks it as
	// rvm-gauntlet's, so a restore after a crashed launch removes it too.
	bootStart = "true # rvm-gauntlet"
	// grokEnvTimeout bounds restoring the environment after the launch context ended.
	grokEnvTimeout = time.Minute
)

// grokEnvLockPath names the per-repo lock serializing a Grok personal
// environment read-modify-write across concurrent launches (double-
// launched rvm-gauntlet). It lives in the cache dir beside the per-
// session agy log; the lock file is removed on release, so retention
// is one file per repo while a launch holds it. The repo reaches the
// file name only as a hash, so no path component can be smuggled in.
func grokEnvLockPath(repo string) (string, error) {
	d, err := rvmCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(d, "rvm-gauntlet", "agy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("grok env lock dir %s: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
	}
	sum := sha256.Sum256([]byte(repo))
	return filepath.Join(dir, "grok-env-"+hex.EncodeToString(sum[:8])+".lock"), nil
}

// acquireGrokEnvLock serializes one repo's environment deploy/restore;
// the caller re-reads the environment inside it.
func acquireGrokEnvLock(repo string) (*trustLock, error) {
	lockPath, err := grokEnvLockPath(repo)
	if err != nil {
		return nil, err
	}
	return acquireTrustLock(lockPath)
}

// bootTailcat puts this session's tailcat block into the repo's personal Grok environment as a boot
// terminal, so the VM the next launch creates starts tailcat on its own. The returned restore puts
// the environment back as it was; call it once the address is in (the VM has booted) or the launch
// failed. The agent's step 1 stays as the fallback when the environment does not apply (a team
// environment, an older grok).
func bootTailcat(ctx context.Context, s *session.Session, env Env) (restore func(), err error) {
	block, err := tailcatBlock(env.Notify.Base, s.Topic, env.PubKey)
	if err != nil {
		return nil, err
	}
	// Grok types a terminal's command into a shell after one round of shell expansion, which empties
	// every $variable in the block; base64 has no character a shell expands.
	command := "echo " + base64.StdEncoding.EncodeToString([]byte(block)) + " | base64 -d | bash"
	repo := "github.com/" + s.Repo
	// Serialize the read-modify-write: two launches for one repo racing
	// here both read the same original and each deployed its own boot
	// terminal over the other's. The restore below re-reads inside the
	// same lock instead of replaying its snapshot, so a rerun removes
	// only the terminal it deployed (compare-and-strip): a peer launch
	// that replaced ours keeps its terminal until its own restore.
	lock, lerr := acquireGrokEnvLock(repo)
	if lerr != nil {
		return nil, fmt.Errorf("lock the Grok environment of %s: %w", repo, lerr)
	}
	original, err := grokEnvJSON(ctx, repo)
	if err != nil {
		lock.release()
		return nil, err
	}
	withBoot, err := withBootTerminal(original, command)
	if err != nil {
		lock.release()
		return nil, err
	}
	if err := deployGrokEnvFrom(ctx, repo, withBoot, original); err != nil {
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

// restoreGrokEnv removes only this launch's boot terminal: inside the
// per-repo lock it re-reads the current environment, and when the boot
// terminal's command is no longer ours (a peer launch replaced it) the
// environment is left untouched for that peer's restore to clean. A
// terminal nobody holds — a crashed earlier launch's — is also removed
// only when it is the one this restore deployed; otherwise the next
// launch's deploy replaces it and its restore strips it.
func restoreGrokEnv(ctx context.Context, repo, command string) error {
	lock, err := acquireGrokEnvLock(repo)
	if err != nil {
		return fmt.Errorf("lock the Grok environment of %s: %w", repo, err)
	}
	defer lock.release()
	current, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return err
	}
	if bootEnvCommand(current) != command {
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

// deployOneGrokEnv is deployGrokEnv's write+readback, split so the caller can
// skip it entirely when nothing changes: a write whose JSON value already is
// the current environment changes nothing, and Grok drops it anyway.
func deployOneGrokEnv(ctx context.Context, repo, envJSON string) error {
	envJSON = strings.TrimRight(envJSON, "\n") + "\n" + grokEnvMark() + "\n"
	if err := rpc(ctx, "SetPersonalEnvironmentJson", map[string]string{"repoUrl": repo, "environmentJson": envJSON}, nil); err != nil {
		return fmt.Errorf("write the Grok environment of %s: %w", repo, err)
	}
	got, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return err
	}
	// Compare JSON values, not text: the server may reformat its stored
	// copy (whitespace, key order, \uXXXX escapes for non-ASCII) on the
	// way back, and a byte compare then reports a taken write as lost.
	if !sameJSON(got, envJSON) {
		return fmt.Errorf("the Grok environment of %s did not take the write", repo)
	}
	return nil
}

// deployGrokEnv saves envJSON as the repo's personal Grok environment and
// reads it back, unless the current environment already holds the same JSON
// value: restore then deploys the pre-boot environment it just replaced, so
// a second identical deploy would pay a set+readback round trip to write
// what is already there. Grok acknowledges, then skips, a write whose text
// matches an earlier version of the environment, so a whitespace nonce
// makes every actual write's text new without changing its JSON value
// (deployOneGrokEnv). Callers hold the per-repo lock (acquireGrokEnvLock)
// across their read-modify-write, so the unchanged check and the write
// it guards cannot interleave with a peer launch's deploy for the repo.
func deployGrokEnv(ctx context.Context, repo, envJSON string) error {
	current, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return err
	}
	return deployGrokEnvFrom(ctx, repo, envJSON, current)
}

// deployGrokEnvFrom is deployGrokEnv over a caller-known current value.
// Both callers read current inside the same per-repo lock this deploy
// runs under, so re-reading it here paid a redundant RPC round trip on
// every grok launch and restore (bootTailcat/restoreGrokEnv each read
// once, then deployGrokEnv read again) for a value the lock guarantees
// cannot have changed in between.
func deployGrokEnvFrom(ctx context.Context, repo, envJSON, current string) error {
	if sameJSON(current, envJSON) || (strings.TrimSpace(current) == "" && strings.TrimSpace(envJSON) == "") {
		return nil
	}
	return deployOneGrokEnv(ctx, repo, envJSON)
}

// sameJSON reports whether a and b hold equal JSON values, whatever their formatting.
// Each side must be exactly one JSON document: a trailing second document
// or garbage ("{} garbage") is not the same value as "{}". Numbers decode
// with UseNumber and compare in normalized decimal form: plain float64
// equates distinct integers past 2^53 (9007199254740993 == 9007199254740992),
// which would read a changed grok environment back as unchanged and skip
// the write, while big.Rat materializes 10^exp and refuses absurd
// exponents (1e10000000 != itself, after seconds of work) — a hostile or
// corrupt env document must compare cheaply and exactly instead.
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
