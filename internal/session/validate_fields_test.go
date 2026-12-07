package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Crafted session files must not reach shell/path/dial sinks: every field
// a later command acts on is validated on Load and on Save/SaveNew.
func TestLoadRejectsCraftedFields(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	cases := map[string]string{
		"0101-000000": `{"id":"0101-000000","backend":"ssh","transport":"ssh","addr":"-oProxyCommand=touch pwned","user":"-evil","agent":"a;b","branch":"-x","base":"zzz","repo":"../evil","dir":"relative/path","workdir":"relative/../evil"}`,
		"0102-000000": `{"id":"0102-000000","backend":"ssh","transport":"tailcat","addr":"evil;rm"}`,
		"0103-000000": `{"id":"0103-000000","backend":"ssh","transport":"ssh","addr":"host:notaport"}`,
		"0104-000000": `{"id":"0104-000000","backend":"ssh","transport":"ssh","addr":"host:22","user":"-bad"}`,
		"0105-000000": `{"id":"0105-000000","backend":"ssh","branch":"-x"}`,
		"0106-000000": `{"id":"0106-000000","backend":"ssh","repo":"../evil"}`,
		"0107-000000": `{"id":"0107-000000","backend":"ssh","dir":"relative"}`,
		"0108-000000": `{"id":"0108-000000","backend":"ssh","workdir":"relative/../evil"}`,
		"0109-000000": `{"id":"0109-000000","backend":"ssh","base":"zzz"}`,
		"0110-000000": `{"id":"0110-000000","backend":"ssh","agent":"a;b"}`,
		"0111-000000": `{"id":"0111-000000","backend":"ssh","deploy_key_id":-1}`,
		"0112-000000": `{"id":"0112-000000","backend":"grok","topic":"evil/topic;rm"}`,
		"0113-000000": `{"id":"0113-000000","backend":"grok","topic":"rvm-XYZ"}`,
		"0114-000000": `{"id":"0114-000000","backend":"ssh","gauntlet_version":"v1.0.0\u001b[31m"}`,
		"0115-000000": `{"id":"0115-000000","backend":"ssh","rvm_version":"v1 0"}`,
	}
	for id, body := range cases {
		if err := os.WriteFile(filepath.Join(st.Dir, id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Load(id); err == nil || !strings.Contains(err.Error(), "corrupt") {
			t.Errorf("Load %s accepted crafted session, err = %v", id, err)
		}
	}
}

func TestSaveRejectsCraftedFields(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	bad := &Session{ID: NewID(time.Now()), Backend: "ssh", Repo: "../evil", Branch: "-x", Base: "zzz", Dir: "relative", Addr: "host:badport", Transport: "ssh", User: "-bad"}
	if err := st.Save(bad); err == nil {
		t.Errorf("Save accepted crafted %+v", bad)
	}
	if err := st.SaveNew(bad); err == nil {
		t.Errorf("SaveNew accepted crafted %+v", bad)
	}
	neg := &Session{ID: NewID(time.Now()), Backend: "ssh", DeployKeyID: -1}
	if err := st.Save(neg); err == nil {
		t.Errorf("Save accepted negative DeployKeyID %+v", neg)
	}
	if err := st.SaveNew(neg); err == nil {
		t.Errorf("SaveNew accepted negative DeployKeyID %+v", neg)
	}
}
