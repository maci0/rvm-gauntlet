package gitrepo

import (
	"context"
	"os"
	"strings"
	"testing"
)

// A driver name containing "=" (filter.a=b.clean, selected by attributes
// as filter=a=b) cannot ride a -c override key: git splits the -c
// argument at its first "=", so "-c filter.a=b.clean=cat" sets filter.a
// and leaves the a=b driver's command live. driverOverrides must pin it
// through the GIT_CONFIG env tier instead, like scripts/sortie-git-safe.sh.
func TestGitCtxIgnoresEqNamedFilterDriver(t *testing.T) {
	dir, script, sentinel := evilRepoAttrs(t, "* filter=a=b\n")
	gitIn(t, dir, "config", "filter.a=b.clean", script)
	gitIn(t, dir, "config", "filter.a=b.smudge", script)

	overrides, envPins, _ := driverOverrides(context.Background(), []string{"-C", dir, "status"})
	if strings.Contains(strings.Join(overrides, " "), "filter.a=b") {
		t.Fatalf("-c overrides carry the =-named driver (git would split at the first =): %v", overrides)
	}
	joinedEnv := strings.Join(envPins, " ")
	if !strings.Contains(joinedEnv, "GIT_CONFIG_KEY_0=filter.a=b.clean") || !strings.Contains(joinedEnv, "GIT_CONFIG_VALUE_0=cat") {
		t.Fatalf("env pins = %v, want filter.a=b.clean pinned to cat", envPins)
	}

	if _, err := GitCtx(context.Background(), "-C", dir, "status", "--porcelain"); err != nil {
		t.Fatalf("GitCtx status: %v", err)
	}
	if _, err := os.Stat(sentinel); err == nil {
		t.Fatal("=-named filter driver executed during GitCtx status")
	}
}
