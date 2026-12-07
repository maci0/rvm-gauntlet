package gitrepo

import "testing"

func TestParseGitHubRemote(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:maci0/zos.git":           "maci0/zos",
		"git@github.com:maci0/zos":               "maci0/zos",
		"https://github.com/maci0/zos.git":       "maci0/zos",
		"https://github.com/maci0/zos/":          "maci0/zos",
		"ssh://git@github.com/maci0/my.repo.git": "maci0/my.repo",
		"https://gitlab.com/maci0/zos.git":       "",
		"/srv/git/zos.git":                       "",
		"git@github.com:maci0/zos.git/extra":     "",
		"https://github.com/maci0":               "",
	} {
		got, ok := ParseGitHubRemote(url)
		if got != want || ok != (want != "") {
			t.Errorf("ParseGitHubRemote(%q) = %q, %v; want %q", url, got, ok, want)
		}
	}
}
