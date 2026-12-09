package backend

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/maci0/sortie/internal/session"
)

// maxGrokAgents is the page GrokSortieAgents asks for. ListBackgroundComposers ignored every offset
// field tried (pageOffset, offset, nextPageOffset), and n=500 returned a whole 203-agent account
// with no hasMore; a list that still reports hasMore fails rather than reads as complete.
const maxGrokAgents = 1000

var (
	grokAgentID = regexp.MustCompile(`^bc-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// sortieAgentName matches nameAgent's titles. rvm-gauntlet 0.12 titled its gauntlet runs the
	// same way, so a match is confirmed by promptMark in the agent's prompt.
	sortieAgentName = regexp.MustCompile(`^(gauntlet|[a-z0-9]+ VM) [^ @]+@[^ ]+ \(([0-9]{8}|[0-9]{4})-[0-9]{6}\)$`)
)

// ValidGrokAgentID reports whether id has the shape of a Grok agent ID (bc-UUID).
func ValidGrokAgentID(id string) bool { return grokAgentID.MatchString(id) }

// GrokAgent is an unarchived Grok agent Release would archive: running, finished, failed, paused,
// or in a state sortie does not recognize (Unknown). Each can hold a VM until archived.
type GrokAgent struct {
	ID, Name string
	Status   Status
	Paused   bool // Status is Stopped, yet the agent still needs an archive
}

// GrokSortieAgents lists the account's GrokAgents that sortie launched, newest first: titled by
// nameAgent and prompted with promptMark. An agent lost before nameAgent ran keeps Grok's own
// title and is not listed; its prompt releases the VM when no machine connects.
func GrokSortieAgents(ctx context.Context) ([]GrokAgent, error) {
	var list struct {
		Composers []struct {
			ID         string `json:"bcId"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			IsArchived bool   `json:"isArchived"`
		} `json:"composers"`
		HasMore bool `json:"hasMore"`
	}
	if err := rpc(ctx, "ListBackgroundComposers", map[string]int{"n": maxGrokAgents}, &list); err != nil {
		return nil, err
	}
	if list.HasMore {
		return nil, fmt.Errorf("grok lists more than %d agents; the rest cannot be read", maxGrokAgents)
	}
	var agents []GrokAgent
	for _, c := range list.Composers {
		st, paused, _ := grokStatusOf(c.ID, c.Status, c.IsArchived) // an unrecognized status is Unknown, listed
		if c.IsArchived || st == Stopped && !paused || !sortieAgentName.MatchString(c.Name) {
			continue
		}
		conv, err := grokConversation(ctx, c.ID)
		if err != nil {
			return nil, fmt.Errorf("read the prompt of agent %s: %w", c.ID, err)
		}
		if len(conv) == 0 || conv[0].Type != "MESSAGE_TYPE_HUMAN" || !strings.Contains(conv[0].Text, promptMark) {
			continue
		}
		agents = append(agents, GrokAgent{ID: c.ID, Name: c.Name, Status: st, Paused: paused})
	}
	return agents, nil
}

// ReleaseGrokAgent archives an agent no session tracks, with Release's checks: a stopped agent
// needs nothing, an unreadable status fails.
func ReleaseGrokAgent(ctx context.Context, id string) error {
	return grok{}.Release(ctx, &session.Session{Agent: id})
}
