package github

import (
	"context"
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
	}
}
