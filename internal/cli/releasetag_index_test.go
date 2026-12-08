package cli

import "testing"

func TestReleaseTagRejectsOutOfRangeLineIndex(t *testing.T) {
	t.Parallel()
	out := "gauntlet 1.0\nmicroagent 2.0"
	for _, lineIndex := range []int{-2, -1, 2, 3, 100} {
		if tag, ok := releaseTag(out, lineIndex, "gauntlet"); ok || tag != "" {
			t.Errorf("releaseTag(out, %d, %q) = %q, %v; want rejection", lineIndex, "gauntlet", tag, ok)
		}
	}
	if tag, ok := releaseTag(out, 0, "gauntlet"); !ok || tag != "v1.0" {
		t.Errorf("releaseTag(out, 0, %q) = %q, %v; want v1.0, true", "gauntlet", tag, ok)
	}
	if tag, ok := releaseTag(out, 1, "microagent"); !ok || tag != "v2.0" {
		t.Errorf("releaseTag(out, 1, %q) = %q, %v; want v2.0, true", "microagent", tag, ok)
	}
}
