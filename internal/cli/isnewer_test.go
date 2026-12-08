package cli

import (
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/version"
)

func TestIsNewer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		tag, version string
		want         bool
	}{
		{"v0.1.2", "0.1.1", true},
		{"v0.1.1", "0.1.1", false},
		{"v0.1.0", "0.1.1", false},
		{"dev", "0.1.1", false},
		{"v9223372036854775808.0.0", "0.0.1", false},
	} {
		if got := version.CompareTags(c.tag, c.version) == 1; got != c.want {
			t.Errorf("CompareTags(%q, %q)==1 = %v, want %v", c.tag, c.version, got, c.want)
		}
	}
}
