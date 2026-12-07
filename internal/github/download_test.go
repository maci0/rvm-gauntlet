package github

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadRefusesForeignHosts(t *testing.T) {
	c := New("")
	for _, url := range []string{
		"http://github.com/x",
		"https://169.254.169.254/latest/meta-data/",
		"https://evil.example.com/x",
		"https://github.com.evil.com/x",
		"not a url",
	} {
		if _, err := c.download(context.Background(), url); err == nil {
			t.Errorf("download(%q) succeeded", url)
		}
		// downloadTo streams the (larger) binary the same way and must refuse the same URLs:
		// it previously had no check at all, so the checksums file was guarded but the
		// binary it verifies was not.
		dst := filepath.Join(t.TempDir(), "bin")
		if _, err := c.downloadTo(context.Background(), url, dst); err == nil {
			t.Errorf("downloadTo(%q) succeeded", url)
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Errorf("downloadTo(%q) left %s behind (stat err %v)", url, dst, err)
		}
	}
}
