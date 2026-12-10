package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

// maxProfileFileBytes caps a --profile-file or --env-file read: each is uploaded whole.
const maxProfileFileBytes = 1 << 20

// envKeyPattern is a shell variable name: launch.sh exports each key, and docker --env-file reads it.
var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// upload is one file a launch copies to the machine.
type upload struct {
	path string
	mode os.FileMode
	data []byte
}

// readProfile loads the script a script profile runs and its env file, before any machine starts.
func (l *launch) readProfile() error {
	f := l.flags
	switch f.profile {
	case remote.ProfileShell:
		return nil
	case remote.ProfileCustom:
		b, err := readLocalFile(f.profileFile)
		if err != nil {
			return fmt.Errorf("--profile-file: %w", err)
		}
		if !bytes.HasPrefix(b, []byte("#!")) {
			return fmt.Errorf("--profile-file %s: no #! line; the machine runs it through its interpreter", textbound.DisplayPath(f.profileFile))
		}
		l.profileScript = b
	default:
		b, ok := remote.ProfileScript(f.profile)
		if !ok {
			return fmt.Errorf("profile %s has no script", f.profile)
		}
		l.profileScript = b
	}
	if f.envFile == "" {
		return nil
	}
	b, err := readLocalFile(f.envFile)
	if err != nil {
		return fmt.Errorf("--env-file: %w", err)
	}
	// Drop one leading UTF-8 BOM (Windows editors): it is not part of the
	// first key, and docker --env-file reads the bytes uploaded here, so the
	// strip must reach both the check and the upload (as in
	// backend.validPubkey and github.checksumFor), not just the check.
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if err := checkEnvFile(b); err != nil {
		return fmt.Errorf("--env-file %s: %w", textbound.DisplayPath(f.envFile), err)
	}
	l.envFile = b
	return nil
}

// readLocalFile reads a regular file without following a final symlink (the env file carries
// secrets), up to maxProfileFileBytes.
func readLocalFile(p string) ([]byte, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	f, err := textbound.OpenNoFollowRegular(abs)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", textbound.DisplayPath(abs), textbound.RedactFSErr(err))
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxProfileFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", textbound.DisplayPath(abs), textbound.RedactFSErr(err))
	}
	if len(b) > maxProfileFileBytes {
		return nil, fmt.Errorf("%s is over %d bytes", textbound.DisplayPath(abs), maxProfileFileBytes)
	}
	return b, nil
}

// checkEnvFile accepts the format both launch.sh and docker run --env-file read the same way: LF
// lines, each empty, a # comment, or NAME=VALUE with a shell variable name. Values never appear in
// an error: they are secrets.
func checkEnvFile(b []byte) error {
	if bytes.ContainsAny(b, "\x00\r") {
		return errors.New("contains NUL or CR; use LF line endings")
	}
	for i, line := range bytes.Split(b, []byte("\n")) {
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		key, _, ok := bytes.Cut(line, []byte("="))
		if !ok || !envKeyPattern.Match(key) {
			return fmt.Errorf("line %d is not NAME=VALUE", i+1)
		}
	}
	return nil
}

// launchProfile uploads a script profile's files and starts it in tmux on the machine.
func (a *App) launchProfile(ctx context.Context, v *vm.VM, s *session.Session, l *launch) error {
	d := sessionDirPath(s)
	args := s.Args
	if s.Profile == remote.ProfileGeekbench {
		args = append([]string{"--geekbench-only"}, args...)
	}
	vars := remote.Vars{
		ID: s.ID, Dir: d, Keep: s.Keep, Cloud: l.backend.Cloud(), Release: backend.ReleaseFile,
		Image: s.Image, Args: args,
	}
	uploads := []upload{
		{d + "/vars", 0o600, vars.Render()},
		{d + "/launch.sh", 0o700, remote.Launch()},
		{d + "/profile", 0o700, l.profileScript},
	}
	if l.envFile != nil {
		uploads = append(uploads, upload{d + "/env", 0o600, l.envFile})
	}
	for _, u := range uploads {
		if err := v.UploadCtx(ctx, u.path, u.mode, bytes.NewReader(u.data)); err != nil {
			return err
		}
	}
	a.step("starting profile %s", s.Profile)
	launchCtx, cancel := context.WithTimeout(ctx, setupTimeout)
	defer cancel()
	if err := v.RunCtx(launchCtx, "bash "+remote.Path(d+"/launch.sh"), nil, a.errWriter(), a.errWriter()); err != nil {
		return fmt.Errorf("profile launch on the machine failed: %w", err)
	}
	return nil
}
