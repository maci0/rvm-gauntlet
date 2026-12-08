package backend

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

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
	original, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return nil, err
	}
	withBoot, err := withBootTerminal(original, command)
	if err != nil {
		return nil, err
	}
	// Restore without the boot terminal, which also drops one a crashed earlier launch left behind.
	back, err := withBootTerminal(original, "")
	if err != nil {
		return nil, err
	}
	if err := deployGrokEnv(ctx, repo, withBoot, env.now()); err != nil {
		return nil, err
	}
	return func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grokEnvTimeout)
		defer cancel()
		if err := deployGrokEnv(rctx, repo, back, env.now()); err != nil && env.Log != nil {
			fmt.Fprintf(env.Log, "warning: could not restore the Grok environment of %s (it still starts tailcat on boot; rerun a launch to clean it): %s\n", repo, textbound.SingleLine(textbound.RedactHome(err.Error())))
		}
	}, nil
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
func deployOneGrokEnv(ctx context.Context, repo, envJSON string, now time.Time) error {
	mark := strings.NewReplacer("0", " ", "1", "\t").Replace(strconv.FormatInt(now.UnixNano(), 2))
	envJSON = strings.TrimRight(envJSON, "\n") + "\n" + mark + "\n"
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
// matches an earlier version of the environment, so a whitespace line
// encoding now makes every actual write's text new without changing its
// JSON value (deployOneGrokEnv).
func deployGrokEnv(ctx context.Context, repo, envJSON string, now time.Time) error {
	current, err := grokEnvJSON(ctx, repo)
	if err != nil {
		return err
	}
	if sameJSON(current, envJSON) || (strings.TrimSpace(current) == "" && strings.TrimSpace(envJSON) == "") {
		return nil
	}
	return deployOneGrokEnv(ctx, repo, envJSON, now)
}

// sameJSON reports whether a and b hold equal JSON values, whatever their formatting.
func sameJSON(a, b string) bool {
	var va, vb any
	return json.Unmarshal([]byte(a), &va) == nil && json.Unmarshal([]byte(b), &vb) == nil && reflect.DeepEqual(va, vb)
}
