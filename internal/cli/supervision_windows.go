package cli

import (
	"context"
	"errors"
)

const monitorSupported = false

func startMonitor(string, bool) (bool, error) {
	return false, errors.New("detached supervision requires Unix")
}
func monitorMain(context.Context, []string) int { return 1 }
