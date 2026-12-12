package remote

import (
	"strings"
	"testing"
)

func TestPaseoProfile(t *testing.T) {
	home := t.TempDir()
	sha := strings.Repeat("a", 64)
	stub := bashStubDir(t, map[string]string{
		"uname": "echo Linux x86_64\n",
		"curl": `case "${!#}" in
 https://github.com/maci0/paseo-bun/releases/latest) echo "https://github.com/maci0/paseo-bun/releases/tag/bun-aot-v${TAG:-1.2.3-bun.4}";;
 */bun-aot-v1.2.3-bun.4/paseo-bun-1.2.3-bun.4-linux-x64-aot.tar.gz.sha256) echo "${HASH:-` + sha + `}  paseo-bun-1.2.3-bun.4-linux-x64-aot.tar.gz";;
 *) exit 88;;
esac`,
	})
	seedBinary(t, home, "paseo-bun", "1.2.3-bun.4-"+sha)
	r := runProfile(t, "profile_paseo.sh", stub, home, nil, nil)
	if r.code != 0 || !strings.Contains(r.stdout, "daemon run --home "+r.d+"/paseo-home") {
		t.Fatalf("%+v", r)
	}
	for _, env := range []string{"TAG=../other", "HASH=invalid", "TAG=1.2.4-bun.1"} {
		if r := runProfile(t, "profile_paseo.sh", stub, home, []string{env}, nil); r.code == 0 {
			t.Fatalf("used stale release for %s", env)
		}
	}
	for _, port := range []string{"0", "65536", "1+2"} {
		if r := runProfile(t, "profile_paseo.sh", stub, home, []string{"PASEO_PORT=" + port}, nil); r.code != 2 {
			t.Fatalf("%+v", r)
		}
	}
}
