package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// AGENTS.md is loaded whole into every agent session; pin its links and
// load-bearing path references so a rename fails make check instead of
// silently misleading agents.
func TestAgentsFileReferences(t *testing.T) {
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatalf("AGENTS.md not readable from test dir: %v", err)
	}
	text := string(b)

	// Every relative markdown link and backticked path in AGENTS.md must exist.
	linkRe := regexp.MustCompile(`\]\(([^)]+)\)`)
	for _, m := range linkRe.FindAllStringSubmatch(text, -1) {
		if _, err := os.Stat(filepath.Join(root, m[1])); err != nil {
			t.Errorf("AGENTS.md link %q: %v", m[1], err)
		}
	}
	pathRe := regexp.MustCompile("`((?:internal|docs)/[A-Za-z0-9_./-]+)`")
	for _, m := range pathRe.FindAllStringSubmatch(text, -1) {
		p := m[1]
		if strings.HasSuffix(p, "/") || strings.Contains(p, "*") {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			t.Errorf("AGENTS.md path %q: %v", p, err)
		}
	}
	// CLAUDE.md must stay a symlink to AGENTS.md (single source).
	if fi, err := os.Lstat(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Errorf("CLAUDE.md: %v", err)
	} else if fi.Mode()&os.ModeSymlink == 0 {
		t.Error("CLAUDE.md is not a symlink to AGENTS.md")
	} else if tgt, _ := os.Readlink(filepath.Join(root, "CLAUDE.md")); tgt != "AGENTS.md" {
		t.Errorf("CLAUDE.md -> %q, want AGENTS.md", tgt)
	}
	// Release asset names AGENTS.md promises must match update's builder.
	if !strings.Contains(text, "checksums.txt") {
		t.Error("AGENTS.md lost the checksums.txt release asset name")
	}
}
