package backend

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestProvisionCloudTopicReader proves Env.TopicReader reaches the cloud prompt: with a
// seeded reader the prompt (and thus the whole launch) is reproducible; with nil the
// production crypto topic is used and still reaches the prompt.
func TestProvisionCloudTopicReader(t *testing.T) {
	t.Parallel()
	var prompt string
	launch := func(_ context.Context, s *session.Session, p string) error {
		prompt = p
		s.Agent = "agent1"
		return nil
	}
	seeded := bytes.NewReader(bytes.Repeat([]byte{0x01}, 16))
	s := &session.Session{ID: "1207-150000"}
	env := Env{PubKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me",
		Notify: ntfy.Default(), Log: &bytes.Buffer{}, TopicReader: seeded}
	// WaitAddress will fail (no VM posts), but the launch prompt is captured first.
	// Cancelled ctx: prompt captured, then the wait aborts instead of polling 10m.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = provisionCloud(ctx, grok{}, s, env, 540, launch)
	wantTopic := "rvm-" + strings.Repeat("01", 16)
	if !strings.Contains(prompt, "https://ntfy.sh/"+wantTopic) {
		t.Errorf("prompt lacks seeded topic %s:\n%s", wantTopic, prompt)
	}
	// Nil reader: prompt still carries a well-formed random topic.
	prompt = ""
	s2 := &session.Session{ID: "1207-150000"}
	env2 := Env{PubKey: env.PubKey, Notify: ntfy.Default(), Log: &bytes.Buffer{}}
	_ = provisionCloud(ctx, grok{}, s2, env2, 540, launch)
	if !strings.Contains(prompt, "https://ntfy.sh/rvm-") {
		t.Errorf("nil-reader prompt lacks crypto topic:\n%s", prompt)
	}
}
