package remote

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSetupZigTarGate drives the real setup.sh Zig block end-to-end (stub
// git/tmux, stub curl serving a crafted tarball + index) and proves the
// pre-extraction listing gate: a good tarball (including internal relative
// symlinks a real Zig tarball carries) installs, while tarballs with a
// ../ member, an escaping symlink, or an absolute symlink target are
// refused before extraction and nothing escapes the staging dir.
func TestSetupZigTarGate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test needs a POSIX shell")
	}
	for _, tool := range []string{"bash", "tar", "xz", "jq", "sha256sum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	type member struct {
		name string
		typ  byte
		link string
		body string
	}
	top := "zig-linux-x86_64-0.13.0"
	good := []member{
		{top + "/", tar.TypeDir, "", ""},
		{top + "/zig", tar.TypeReg, "", "#!/bin/sh\necho zig\n"},
		{top + "/lib/libzig.a", tar.TypeReg, "", "lib\n"},
		{top + "/lib/zig-link", tar.TypeSymlink, "libzig.a", ""},
		{top + "/sub/up", tar.TypeSymlink, "../lib/libzig.a", ""},
	}
	evilLink := []member{
		{top + "/", tar.TypeDir, "", ""},
		{top + "/zig", tar.TypeReg, "", "x\n"},
		{top + "/evil", tar.TypeSymlink, "../../../outside", ""},
		{top + "/evil/victim.txt", tar.TypeReg, "", "PWNED\n"},
	}
	evilPath := []member{
		{top + "/", tar.TypeDir, "", ""},
		{top + "/zig", tar.TypeReg, "", "x\n"},
		{"../outside/victim.txt", tar.TypeReg, "", "PWNED\n"},
	}
	evilAbs := []member{
		{top + "/", tar.TypeDir, "", ""},
		{top + "/zig", tar.TypeReg, "", "x\n"},
		{top + "/abs", tar.TypeSymlink, "/etc", ""},
	}
	// The gate shells out to tar -tJf/-tvJf/-xJf, so a tarball must be xz;
	// github.com/klauspost/compress is not a dependency, and xz via python3
	// in the test would couple CI to it. Craft the .tar.xz with the system
	// xz binary when present (skipped above when absent).
	buildXZ := func(t *testing.T, members []member) (tarPath, sha string) {
		t.Helper()
		dir := t.TempDir()
		tarPath = filepath.Join(dir, "zig.tar.xz")
		plain := filepath.Join(dir, "zig.tar")
		f, err := os.Create(plain)
		if err != nil {
			t.Fatal(err)
		}
		tw := tar.NewWriter(f)
		for _, m := range members {
			hdr := &tar.Header{Name: m.name, Typeflag: m.typ, Linkname: m.link, Mode: 0o755}
			if m.typ == tar.TypeReg {
				hdr.Size = int64(len(m.body))
			}
			if err := tw.WriteHeader(hdr); err != nil {
				t.Fatal(err)
			}
			if m.typ == tar.TypeReg {
				if _, err := tw.Write([]byte(m.body)); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("xz", "-kf", plain).CombinedOutput()
		if err != nil {
			t.Fatalf("xz: %v\n%s", err, out)
		}
		// xz -k keeps plain; setup.sh expects the .tar.xz path.
		if err := os.Rename(plain+".xz", tarPath); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(tarPath)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		return tarPath, hex.EncodeToString(sum[:])
	}
	runCase := func(t *testing.T, name string, members []member, wantOK bool) {
		t.Helper()
		tarPath, sha := buildXZ(t, members)
		home := t.TempDir()
		d := filepath.Join(home, ".sortie", "idz")
		outside := filepath.Join(home, "outside")
		if err := os.MkdirAll(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "victim.txt"), []byte("original\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		work := filepath.Join(home, ".sortie", "idz", "r")
		if err := os.MkdirAll(work, 0o755); err != nil {
			t.Fatal(err)
		}
		callLog := filepath.Join(home, "calls")
		gitStub := "#!/bin/bash\necho \"git $*\" >> \"$HOME/calls\"\ncase \"$1\" in\n remote) if [ \"$2\" = get-url ]; then echo \"https://github.com/o/r.git\"; fi ;;\nesac\nexit 0\n"
		tmuxStub := "#!/bin/bash\necho \"tmux $*\" >> \"$HOME/calls\"\nif [ \"$1\" = has-session ]; then exit 1; fi\nexit 0\n"
		// curl stub: index fetch prints JSON naming the crafted tarball;
		// tarball fetch copies it. The URL in the index is the https
		// ziglang.org form setup.sh requires; the stub ignores host.
		curlStub := fmt.Sprintf(`#!/bin/bash
for a in "$@"; do case "$a" in -o) out=1;; https://ziglang.org/download/index.json) mode=index;; esac; done
if [ "$mode" = index ]; then
  printf '{"0.13.0":{"x86_64-linux":{"tarball":"https://ziglang.org/download/0.13.0/t.tar.xz","shasum":"%s"}}}'
  exit 0
fi
prev=""
for a in "$@"; do if [ "$prev" = -o ]; then cp %q "$a"; fi; prev="$a"; done
exit 0
`, sha, tarPath)
		// sha256sum must consume stdin: setup pipes the check line into
		// `sha256 -c -`; a stub that exits without reading can SIGPIPE the
		// echo under pipefail and kill setup before the gate, flakily.
		okStub := "#!/bin/bash\ncat >/dev/null\nexit 0\n"
		// build.zig.zon lives in $WORKDIR (setup cd's there before the Zig block).
		if err := os.WriteFile(filepath.Join(work, "build.zig.zon"), []byte(`.minimum_zig_version = "0.13.0",`), 0o644); err != nil {
			t.Fatal(err)
		}
		for fileName, body := range map[string]string{
			"bin/git": gitStub, "bin/tmux": tmuxStub, "bin/curl": curlStub,
			"bin/sha256sum": okStub,
		} {
			if err := os.WriteFile(filepath.Join(d, fileName), []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(d, "setup.sh"), Setup(), 0o755); err != nil {
			t.Fatal(err)
		}
		// Workdir must keep its .git so setup skips cloning (git stub only
		// echoes; a real clone is beside the point here).
		if err := os.MkdirAll(filepath.Join(work, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		vars := Vars{ID: "idz", Dir: d, Repo: "o/r", Branch: "main", Workdir: "~/.sortie/idz/r"}
		if err := os.WriteFile(filepath.Join(d, "vars"), vars.Render(), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", filepath.Join(d, "setup.sh"))
		cmd.Env = []string{
			"HOME=" + home,
			"PATH=" + filepath.Join(d, "bin") + ":/usr/bin:/bin",
		}
		out, err := cmd.CombinedOutput()
		victim, _ := os.ReadFile(filepath.Join(outside, "victim.txt"))
		if string(victim) != "original\n" {
			t.Fatalf("%s: victim.txt escaped: %q\nsetup: %s", name, victim, out)
		}
		if wantOK {
			if err != nil {
				t.Fatalf("%s: setup.sh failed, want install:\n%s", name, out)
			}
			if _, serr := os.Stat(filepath.Join(home, ".sortie", "zig", "0.13.0", "zig")); serr != nil {
				t.Fatalf("%s: zig not installed: %v\nsetup: %s", name, serr, out)
			}
			if left, _ := filepath.Glob(filepath.Join(d, "zig-*")); len(left) != 0 {
				t.Errorf("%s: install left temp files in the session dir: %v", name, left)
			}
			return
		}
		if err == nil {
			t.Fatalf("%s: setup.sh succeeded, want gate refusal:\n%s", name, out)
		}
		if _, serr := os.Stat(filepath.Join(home, ".sortie", "zig", "0.13.0", "zig")); serr == nil {
			t.Errorf("%s: zig published despite gate refusal", name)
		}
		if !strings.Contains(string(out), "unsafe entry") && !strings.Contains(string(out), "escaping link") {
			t.Errorf("%s: refusal did not name the gate:\n%s", name, out)
		}
		_ = callLog
	}
	runCase(t, "good", good, true)
	runCase(t, "evil-link", evilLink, false)
	runCase(t, "evil-path", evilPath, false)
	runCase(t, "evil-abslink", evilAbs, false)
}
