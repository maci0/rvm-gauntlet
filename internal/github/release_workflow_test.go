package github

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestReleaseWorkflowPublishOrdering pins the failure-path ordering in
// .github/workflows/release.yml's Publish step: the release must stay hidden
// (a draft) from the first mutating call until the uploaded asset set has
// been read back and verified. The old order edited title/notes before the
// upload and, on an already-published rerun, clobbered live assets in place
// (`gh release upload --clobber` deletes each asset before re-uploading it),
// so a mid-upload failure left `update` reading new notes over a torn asset
// set. It also pins the upload to the explicit asset list: the previous
// directory glob matched the SBOM as well, uploading it twice, and would
// have shipped any stray file in the directory.
//
// The workflow file is the artifact under test (CI wiring, not a Go API), so
// this reads it relative to this source file. Assertions run on the Publish
// step's code lines only (comment lines stripped: the header comment names
// the upload command, and explanatory comments quote the old glob).
func TestReleaseWorkflowPublishOrdering(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(thisFile), "..", "..", ".github", "workflows", "release.yml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read release workflow: %v", err)
	}
	ci := strings.Index(string(data), "name: Publish")
	if ci < 0 {
		t.Fatal("release workflow has no Publish step")
	}
	var code []string
	for ln := range strings.SplitSeq(string(data)[ci:], "\n") {
		if s := strings.TrimSpace(ln); s != "" && !strings.HasPrefix(s, "#") {
			code = append(code, ln)
		}
	}
	y := strings.Join(code, "\n")

	upload := strings.Index(y, "gh release upload")
	if upload < 0 {
		t.Fatal("Publish step has no gh release upload")
	}
	hide := y[:upload]
	if !strings.Contains(hide, "--draft=true") {
		t.Error("no pre-upload call hides an already-published release (expected an edit setting --draft=true before the upload)")
	}
	if strings.Contains(hide, "--notes-file") && !strings.Contains(hide[upload-1:], "--draft=false") {
		// Notes may be written by the create call (invisible draft) or the
		// final undrafting edit, never by an edit before the upload.
		if i := strings.Index(hide, "gh release edit"); i >= 0 && strings.Contains(hide[i:], "--notes-file") {
			t.Error("notes are edited before the upload while an already-published release may be live; notes must be written after the verified upload")
		}
	}

	after := y[upload:]
	readback := strings.Index(after, "--json assets")
	if readback < 0 {
		t.Error("published asset set is never read back before undrafting")
	}
	undraft := strings.Index(after, "--draft=false")
	if undraft < 0 {
		t.Error("release is never undrafted after the upload")
	}
	if readback >= 0 && undraft >= 0 && readback > undraft {
		t.Error("asset read-back happens after undrafting; a dropped or renamed asset would publish unseen")
	}

	// The explicit asset variable, not a directory glob: the glob double-ships
	// the SBOM and any stray file.
	upLine := after[:strings.Index(after, "\n")]
	if strings.Contains(upLine, "*") {
		t.Errorf("release upload line still globs: %s", strings.TrimSpace(upLine))
	}
	for _, want := range []string{
		"rvm-gauntlet_${v}_linux_amd64", "rvm-gauntlet_${v}_linux_arm64",
		"rvm-gauntlet_${v}_darwin_amd64", "rvm-gauntlet_${v}_darwin_arm64",
		"dist/checksums.txt", "dist/LICENSE", "dist/THIRD-PARTY-LICENSES.txt",
		"rvm-gauntlet_${v}.cdx.json",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("explicit asset list misses %q", want)
		}
	}
}
