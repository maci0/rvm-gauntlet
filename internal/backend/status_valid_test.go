package backend

import (
	"context"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

type bogusStatusBackend struct{ st Status }

func (b bogusStatusBackend) Cloud() bool     { return true }
func (b bogusStatusBackend) Workdir() string { return "/tmp" }
func (b bogusStatusBackend) Provision(context.Context, *session.Session, Env) error {
	return nil
}
func (b bogusStatusBackend) Status(context.Context, *session.Session) Status { return b.st }
func (b bogusStatusBackend) Release(context.Context, *session.Session) error { return nil }

type bogusStatusErrBackend struct{ st Status }

func (b bogusStatusErrBackend) Cloud() bool     { return true }
func (b bogusStatusErrBackend) Workdir() string { return "/tmp" }
func (b bogusStatusErrBackend) Provision(context.Context, *session.Session, Env) error {
	return nil
}
func (b bogusStatusErrBackend) Status(context.Context, *session.Session) Status { return b.st }
func (b bogusStatusErrBackend) StatusErr(context.Context, *session.Session) (Status, error) {
	return b.st, nil
}
func (b bogusStatusErrBackend) Release(context.Context, *session.Session) error { return nil }

func TestStatusValid(t *testing.T) {
	t.Parallel()
	for _, st := range []Status{Running, Stopped, Refused, Finished, Failed, Unknown} {
		if !st.Valid() {
			t.Errorf("Status(%q).Valid() = false, want true", st)
		}
	}
	for _, st := range []Status{"", "runing", "done", "RUNNING"} {
		if st.Valid() {
			t.Errorf("Status(%q).Valid() = true, want false", st)
		}
	}
}

func TestStatusErrOfCoercesForeignStatus(t *testing.T) {
	t.Parallel()
	s := &session.Session{ID: "1207-150000", Backend: "grok"}
	for name, b := range map[string]Backend{
		"plain":       bogusStatusBackend{st: "bogus"},
		"statusErr":   bogusStatusErrBackend{st: "bogus"},
		"plain empty": bogusStatusBackend{st: ""},
	} {
		st, err := StatusErrOf(context.Background(), b, s)
		if st != Unknown {
			t.Errorf("%s: StatusErrOf = %q, want Unknown", name, st)
		}
		if err == nil || !strings.Contains(err.Error(), "unrecognized status") {
			t.Errorf("%s: err = %v, want unrecognized status cause", name, err)
		}
	}
	// A known status passes through untouched, no synthetic cause.
	st, err := StatusErrOf(context.Background(), bogusStatusBackend{st: Running}, s)
	if st != Running || err != nil {
		t.Errorf("known status: got %q, %v; want Running, nil", st, err)
	}
}
