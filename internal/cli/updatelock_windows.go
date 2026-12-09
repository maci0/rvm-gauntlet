//go:build windows

package cli

// lockInstallDir is unreachable on Windows: replaceFileAt refuses self-update there before locking.
func lockInstallDir(string) (func(), error) { return func() {}, nil }
