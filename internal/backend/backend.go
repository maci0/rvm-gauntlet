// Package backend provides the machines sessions run on. A backend makes a machine reachable over SSH
// (Provision), reports on it (Status) and gives it back (Release); everything else runs over SSH and is
// backend-independent.
//
// Backends register by name in init; adding one is a new file with a Register call.
package backend

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/maci0/sortie/internal/ntfy"
	"github.com/maci0/sortie/internal/session"
)

// Status is a machine's state as far as a session cares.
type Status string

const (
	Running  Status = "running"
	Stopped  Status = "stopped"  // ended, archived, closed, or no run on the host
	Refused  Status = "refused"  // the provider would not start it (plan limit)
	Finished Status = "finished" // the agent ended its turn; its VM runs until the provider recycles it
	Failed   Status = "failed"
	Unknown  Status = "unknown" // the provider or host could not be asked
)

// Valid reports whether s is one of the statuses above, the only ones
// backends return. StatusErrOf maps any other value (a test double, a
// misspelled variant) to Unknown, the direction the fail-closed switches
// in Release/provisionCloud already treat as safe.
func (s Status) Valid() bool {
	switch s {
	case Running, Stopped, Refused, Finished, Failed, Unknown:
		return true
	}
	return false
}

// Env is what a backend may use while provisioning.
type Env struct {
	PubKey string // authorized_keys line the machine's SSH server must accept
	// Message is extra instructions for a cloud agent (--message), checked by ValidateMessage; may be empty.
	Message string
	// BootTailcat lets grok start tailcat from the repo's cloud environment at VM boot (bootTailcat).
	// A func so only the grok path pays its store scan, once. True only when no other launch for the
	// repo still waits for its address: the environment is per repo, and a VM boots with whatever it
	// holds then.
	BootTailcat func() bool
	Notify      *ntfy.Client // address channel for cloud agents
	Log         io.Writer    // progress output
	// Persist, when set, records s (including a just-started cloud Agent) before
	// provisionCloud's long address wait, so a kill there cannot orphan the VM.
	Persist func(*session.Session) error
	// TopicReader supplies ntfy-topic entropy; nil uses crypto/rand. A simulator passes a
	// seeded reader here instead of weakening NewTopic globally.
	TopicReader io.Reader
	// Now supplies the wall clock for persisted instants (grok trust decided_at); nil uses
	// time.Now. A simulator fixes it to replay byte-for-byte.
	Now func() time.Time
}

// Backend is one kind of machine.
type Backend interface {
	// Cloud reports whether the machine is a disposable VM held by a cloud agent. Cloud machines get a
	// release file that ends the agent's turn; a server you own does not.
	Cloud() bool
	// Workdir is where the repo is checked out on the machine; {id} and {repo} are substituted.
	Workdir() string
	// Provision makes a machine reachable and records how in s.Transport, s.Addr and s.User. It may
	// record s.Agent before failing, so Release can clean up.
	Provision(ctx context.Context, s *session.Session, env Env) error
	// Status reports the machine's state. status and ls bound it with a one-minute context
	// (probeTimeout); provisionCloud passes its launch context. Implementations should still return promptly.
	Status(ctx context.Context, s *session.Session) Status
	// Backends with a readable failure cause also implement optional
	// StatusErr(ctx, s) (Status, error), read through StatusErrOf: Status
	// plus the error that made an Unknown state unreadable.
	// Release gives the machine back: ends the cloud agent, or nothing for a server you own.
	Release(ctx context.Context, s *session.Session) error
}

// Factory builds a backend from its up options.
type Factory func(opts map[string]string) (Backend, error)

var registry = map[string]Factory{}

// Register makes a backend available under name; call it from init. name must
// satisfy session.KnownBackend (the list session files are validated against),
// so a new backend is added there first.
func Register(name string, f Factory) {
	if !session.KnownBackend(name) {
		panic("backend: registration of unknown backend " + name + " (add it to session's known-backend list)")
	}
	if _, dup := registry[name]; dup {
		panic("backend: duplicate registration of " + name)
	}
	registry[name] = f
}

var namesOnce sync.Once
var namesCache []string

// Names lists the registered backends, sorted. The registry only grows in
// init, so the list is built once on first use; callers get a copy.
func Names() []string {
	namesOnce.Do(func() {
		namesCache = make([]string, 0, len(registry))
		for n := range registry {
			namesCache = append(namesCache, n)
		}
		slices.Sort(namesCache)
	})
	return append([]string(nil), namesCache...)
}

// New builds the backend called name. An unknown name is quoted (%q, single
// line) in the error, so a typo'd SORTIE_BACKEND is identifiable from it alone.
func New(name string, opts map[string]string) (Backend, error) {
	f, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown backend %q (one of: %s)", name, strings.Join(Names(), ", "))
	}
	return f(opts)
}

// StatusErrOf reports b's status with its cause when unreadable. A backend
// without StatusErr (test doubles, future kinds) reports plain Status with
// no cause, never a guessed one. An invalid status becomes Unknown.
func StatusErrOf(ctx context.Context, b Backend, s *session.Session) (Status, error) {
	var st Status
	var err error
	if se, ok := b.(interface {
		StatusErr(context.Context, *session.Session) (Status, error)
	}); ok {
		st, err = se.StatusErr(ctx, s)
	} else {
		st = b.Status(ctx, s)
	}
	if !st.Valid() {
		if err == nil {
			err = fmt.Errorf("backend returned unrecognized status %q", string(st))
		}
		return Unknown, err
	}
	return st, err
}

// Workdir resolves b's checkout path for a session.
func Workdir(b Backend, s *session.Session) string {
	r := strings.NewReplacer("{id}", s.ID, "{repo}", s.Repo[strings.LastIndex(s.Repo, "/")+1:])
	return r.Replace(b.Workdir())
}
