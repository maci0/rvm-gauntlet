package cli

import "testing"

func TestIsNewer(t *testing.T) {
	cases := []struct {
		tag, version string
		want         bool
	}{
		{"v0.1.2", "0.1.1", true},
		{"v0.2.0", "0.1.1", true},
		{"v1.0.0", "0.1.1", true},
		{"v0.1.1", "0.1.1", false},
		{"v0.1.0", "0.1.1", false},
		{"v0.10.0", "0.9.9", true},
		{"v0.9.9", "v0.10.0", false},
		{"v0.1.2", "dev", false},
		{"nightly", "0.1.1", false},
		{"v0.1", "0.1.1", false},
	}
	for _, c := range cases {
		if got := isNewer(c.tag, c.version); got != c.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", c.tag, c.version, got, c.want)
		}
	}
	if !isOlder("v0.1.0", "0.1.1") || isOlder("v0.1.1", "dev") || isOlder("dev", "0.1.1") {
		t.Errorf("isOlder misclassifies a downgrade or an unparseable version")
	}
}
