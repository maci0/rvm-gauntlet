package cli

import "testing"

func TestIsOlder(t *testing.T) {
	cases := []struct {
		tag, version string
		want         bool
	}{
		{"v0.1.2", "0.1.1", false},
		{"v0.2.0", "0.1.1", false},
		{"v1.0.0", "0.1.1", false},
		{"v0.1.1", "0.1.1", false},
		{"v0.1.0", "0.1.1", true},
		{"v0.10.0", "0.9.9", false},
		{"v0.9.9", "v0.10.0", true},
		{"v0.1.2", "dev", false},
		{"nightly", "0.1.1", false},
		{"v0.1", "0.1.1", false},
	}
	for _, c := range cases {
		if got := olderThree(c.tag, c.version); got != c.want {
			t.Errorf("olderThree(%q, %q) = %v, want %v", c.tag, c.version, got, c.want)
		}
	}
}
