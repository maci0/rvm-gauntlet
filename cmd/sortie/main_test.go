package main

import "testing"

func TestBuildVersion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		stamped, mod string
		want         string
	}{
		{"release stamp", "0.14.0", "", "0.14.0"},
		{"release stamp with v", "v0.14.0", "", "0.14.0"},
		{"stamp wins over module", "0.14.0", "v0.13.0", "0.14.0"},
		{"go install vX.Y.Z", "dev", "v0.14.0", "0.14.0"},
		{"go install @main", "dev", "v0.13.1-0.20261210171338-079dd6e5b2a1", "0.13.1-0.20261210171338-079dd6e5b2a1"},
		{"local build", "dev", "(devel)", "dev"},
		{"no build info", "dev", "", "dev"},
		{"empty stamp", "", "v0.14.0", "0.14.0"},
	}
	for _, c := range cases {
		if got := buildVersion(c.stamped, c.mod); got != c.want {
			t.Errorf("%s: buildVersion(%q, %q) = %q, want %q", c.name, c.stamped, c.mod, got, c.want)
		}
	}
}

// TestModuleVersionLocalBuild pins the local-build half of the fallback: a test
// binary of a worktree module carries "(devel)", never a release version.
func TestModuleVersionLocalBuild(t *testing.T) {
	t.Parallel()
	if got := moduleVersion(); got != "" {
		t.Errorf("moduleVersion() = %q, want \"\" for a worktree build", got)
	}
}
