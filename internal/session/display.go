package session

import (
	"errors"
	"fmt"
	"os"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

func storeErr(dir string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session store %s: no such file", textbound.DisplayPath(dir))
	}
	return fmt.Errorf("session store %s: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
}
