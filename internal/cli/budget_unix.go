//go:build unix

package cli

func lockBudget(dir string) (func(), error) { return lockInstallDir(dir) }
