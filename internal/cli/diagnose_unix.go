//go:build !windows

package cli

import "os"

func createDiagnosticFile(dir string) (*os.File, error) {
	return os.CreateTemp(dir, "sortie-diagnose-*.json")
}
