package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// displayDir renders the store dir for shareable errors: the default store
// lives under $HOME, so the raw path names the user.
func displayDir(dir string) string {
	if home, err := HomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel == "." {
				return "~"
			}
			return "~" + string(filepath.Separator) + rel
		}
	}
	clean := filepath.Clean(dir)
	parts := strings.Split(clean, string(filepath.Separator))
	if len(parts) >= 2 {
		return strings.Join(parts[len(parts)-2:], string(filepath.Separator))
	}
	return filepath.Base(clean)
}

// storeInner drops the path-carrying layer from a filesystem error.
func storeInner(err error) error {
	var pe *os.PathError
	var le *os.LinkError
	var se *os.SyscallError
	switch {
	case errors.As(err, &pe):
		return pe.Err
	case errors.As(err, &le):
		return le.Err
	case errors.As(err, &se):
		return se.Err
	default:
		return err
	}
}

// storeErr wraps a store filesystem error without its username-bearing path.
func storeErr(dir string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session store %s: no such file", displayDir(dir))
	}
	return fmt.Errorf("session store %s: %w", displayDir(dir), storeInner(err))
}
