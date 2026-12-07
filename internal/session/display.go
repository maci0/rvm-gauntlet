package session

import (
	"errors"
	"fmt"
	"os"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// Shareable-path and filesystem-error rendering live in textbound, the
// display-bounding layer below session; storeInner/displayDir were
// byte-identical copies of vm's unwrapPathErr/DisplayPath that could drift.

// displayDir renders the store dir for shareable errors: the default store
// lives under $HOME, so the raw path names the user.
func displayDir(dir string) string { return textbound.DisplayPath(dir) }

// storeInner drops the path-carrying layer from a filesystem error.
// Wrapping with %w keeps errors.Is working, so ErrNotExist is returned
// unchanged (its %w chain still matches); other errors delegate to
// textbound.RedactFSErr's identical unwrapping.
func storeInner(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return err
	}
	return textbound.RedactFSErr(err)
}

// storeErr wraps a store filesystem error without its username-bearing path.
func storeErr(dir string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session store %s: no such file", displayDir(dir))
	}
	return fmt.Errorf("session store %s: %w", displayDir(dir), storeInner(err))
}
