package github

import "testing"

func TestRepoEscapedRejectsTraversalAndInjection(t *testing.T) {
	for _, bad := range []string{
		"../evil", "a/b/c", "a/../b", "a/b?x=1", "a/b#frag", "a/b c",
		"a%2Fb", "a/b%2f..", "", "a/", "/b", "a/b\n-evil", "a", ".", "..",
		"a:b/c", "a/b;rm", "a\\b/c",
	} {
		if _, err := repoEscaped(bad); err == nil {
			t.Errorf("repoEscaped(%q) succeeded, want error", bad)
		}
	}
	for repo, want := range map[string]string{
		"maci0/rvm-gauntlet": "maci0/rvm-gauntlet",
		"a_b.c-d/e_f.g-h":    "a_b.c-d/e_f.g-h",
	} {
		got, err := repoEscaped(repo)
		if err != nil || got != want {
			t.Errorf("repoEscaped(%q) = %q, %v; want %q", repo, got, err, want)
		}
	}
}
