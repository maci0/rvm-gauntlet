package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/maci0/sortie/internal/github"
	"github.com/maci0/sortie/internal/ntfy"
	"github.com/maci0/sortie/internal/textbound"
)

// Rendezvous names, as recorded in session.Rendezvous ("" is RendezvousNtfy).
const (
	RendezvousNtfy   = "ntfy"
	RendezvousGitRef = "gitref"
)

// Rendezvous carries a cloud VM's tailcat address to the launcher under the session's random topic:
// the VM's bootstrap runs postCmd, and the launcher runs WaitAddress. docs/rendezvous/ compares them.
type Rendezvous interface {
	// describe ends the prompt sentence "It ... accepts only my public key, and ...".
	describe() string
	// postCmd is a shell command that posts addr (a shell expression, spliced inside double
	// quotes) to topic and exits nonzero on failure. topic is validPromptTopic-checked.
	postCmd(topic, addr string) (string, error)
	// WaitAddress blocks until the address for topic arrives (see ntfy.Client.WaitAddress).
	WaitAddress(ctx context.Context, topic string, timeout time.Duration, alive func() error) (string, error)
}

// NtfyRendezvous posts the address to an ntfy topic: docs/rendezvous/ntfy.md.
type NtfyRendezvous struct{ *ntfy.Client }

func (NtfyRendezvous) describe() string { return "sends the address to my private ntfy.sh topic" }

func (n NtfyRendezvous) postCmd(topic, addr string) (string, error) {
	// Base and topic are spliced unquoted into the shell block: validPromptBase and
	// validPromptTopic (tailcatBlockPost) keep shell syntax and URL reshaping out.
	if err := validPromptBase(n.Base); err != nil {
		return "", err
	}
	return `curl -fsS -m 20 -o /dev/null -d "tailcat=` + addr + `" ` + strings.TrimSuffix(n.Base, "/") + "/" + topic, nil
}

// GitRefRendezvous has the VM push the address as the message of a commit to refs/sortie/<topic> in
// the session's private GitHub repo, with the push credentials the provider gives the VM; the
// launcher reads and deletes the ref with its own token. docs/rendezvous/gitref.md.
type GitRefRendezvous struct {
	Timing *ntfy.Client   // poll interval, sleep and clock for the wait; its server is not used
	GH     *github.Client // reads and deletes the ref
	Repo   string         // owner/name
	Log    io.Writer      // a failed ref delete is warned here
}

func (GitRefRendezvous) describe() string {
	return "pushes the address to a hidden ref in my private GitHub repository"
}

func (g GitRefRendezvous) postCmd(topic, addr string) (string, error) {
	if err := github.ValidRepo(g.Repo); err != nil {
		return "", err
	}
	// The push's stderr is dropped: a failure message can echo the credential URL the provider's
	// git config rewrites github.com to, and the agent's tool output reaches the conversation. The
	// leading + lets a retry replace this session's own ref with a fresh commit.
	return `{ tc_g=$(mktemp -d) && git -C "$tc_g" init -q && tc_c=$(printf 'tailcat=%s\n' "` + addr + `" | git -C "$tc_g" -c user.name=sortie -c user.email=sortie@localhost commit-tree "$(git -C "$tc_g" hash-object -w -t tree --stdin </dev/null)") && GIT_TERMINAL_PROMPT=0 git -C "$tc_g" push -q https://github.com/` + g.Repo + ` "+$tc_c:refs/sortie/` + topic + `" 2>/dev/null; tc_grc=$?; rm -rf "$tc_g"; [ "$tc_grc" -eq 0 ]; }`, nil
}

// WaitAddress polls refs/sortie/<topic> until it carries an address, then deletes the ref. A ref
// whose message holds no address is an error: only this session's topic names it.
func (g GitRefRendezvous) WaitAddress(ctx context.Context, topic string, timeout time.Duration, alive func() error) (string, error) {
	addr, err := g.Timing.WaitWith(ctx, func(ctx context.Context) (string, error) {
		msg, err := g.GH.SortieRefMessage(ctx, g.Repo, topic)
		if err != nil || msg == "" {
			return "", err
		}
		if a := ntfy.AddressIn(msg); a != "" {
			return a, nil
		}
		return "", errors.New("the session's git ref holds no tailcat address")
	}, timeout, alive)
	if err != nil {
		return "", err
	}
	if derr := g.GH.DeleteSortieRef(ctx, g.Repo, topic); derr != nil && g.Log != nil {
		fmt.Fprintf(g.Log, "warning: could not delete refs/sortie/%s in %s; delete it by hand: %s\n", topic, g.Repo,
			textbound.SingleLine(textbound.RedactHome(derr.Error())))
	}
	return addr, nil
}
