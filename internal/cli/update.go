package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maci0/sortie/internal/github"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/version"
)

// update replaces the running binary with the latest release, verified against its checksums.txt.
func (a *App) update(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	a.setUsage(fs, "sortie update [--check]", "")
	checkOnly := fs.Bool("check", false, "only report whether a newer release exists")
	fs.BoolVar(checkOnly, "c", false, "short for --check")
	help, err := a.parseFlagsErr(fs, args)
	if help {
		return nil
	}
	if err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usageErrf("update takes no arguments")
	}
	// Windows ships no release binary (README: compile-only) and replaceFile
	// refuses it too, but only after the API check and a full download of a
	// windows asset that never exists. Refuse up front; --check stays
	// available there since it only reads the latest tag.
	if runtime.GOOS == "windows" && !*checkOnly {
		return fmt.Errorf("self-update is not supported on Windows; download the release manually")
	}
	// Optional: a public release downloads anonymously — but a token
	// error (broken gh, unreadable credential store) must not read as
	// "no token configured": the anonymous fallback is rate-limited, so
	// warn with the cause before proceeding without it.
	token, terr := github.TokenCtx(ctx)
	if terr != nil && ctx.Err() == nil {
		fmt.Fprintf(a.Err, "warning: GitHub token unavailable (%s); checking for a release anonymously\n", textbound.SingleLine(textbound.RedactHome(terr.Error())))
	}
	gh := github.New(token).WithNow(a.Now).WithSleep(a.Sleep)
	rel, err := gh.LatestRelease(ctx, github.Self.Repo)
	if err != nil {
		return err
	}
	tag := rel.Tag
	current := "v" + strings.TrimPrefix(a.Version, "v")
	if tag == current || version.CompareTags(tag, a.Version) == 0 || olderThree(tag, a.Version) {
		// Equal, or running ahead of the latest release: never downgrade.
		if a.json {
			return a.emit(updateResult{Current: a.Version, Latest: textbound.SingleLine(tag)})
		}
		fmt.Fprintf(a.Out, "sortie %s is the latest release\n", textbound.SingleLine(a.Version))
		return nil
	}
	if *checkOnly {
		// tag comes from the release API: collapse controls so a hostile
		// tag cannot forge a second line or repaint the terminal.
		if a.json {
			if err := a.emit(updateResult{Current: a.Version, Latest: textbound.SingleLine(tag), UpdateAvailable: true}); err != nil {
				return err
			}
		} else {
			fmt.Fprintf(a.Out, "sortie %s is available (running %s); run sortie update\n", textbound.SingleLine(tag), textbound.SingleLine(a.Version))
		}
		// An outcome code of its own (EXIT STATUS), so a script can tell it from a failed check.
		return exitCode(exitUpdateAvailable)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	cache, err := cacheDir()
	if err != nil {
		return err
	}
	path, tag, _, err := gh.FetchRelease(ctx, github.Self, cache, rel)
	if err != nil {
		return err
	}
	keptPrev, err := replaceFileAt(path, self, a.now())
	if err != nil {
		return fmt.Errorf("replace %s: %w", textbound.DisplayPath(self), err)
	}
	if a.json {
		res := updateResult{Current: a.Version, Latest: textbound.SingleLine(tag), Changed: true}
		if keptPrev {
			res.Previous = optional(textbound.DisplayPath(self + ".prev"))
		}
		return a.emit(res)
	}
	if keptPrev {
		fmt.Fprintf(a.Out, "sortie updated %s -> %s (%s); previous binary kept at %s\n", textbound.SingleLine(a.Version), textbound.SingleLine(tag), textbound.DisplayPath(self), textbound.DisplayPath(self+".prev"))
	} else {
		fmt.Fprintf(a.Out, "sortie updated %s -> %s (%s); no previous binary kept (could not preserve %s)\n", textbound.SingleLine(a.Version), textbound.SingleLine(tag), textbound.DisplayPath(self), textbound.DisplayPath(self+".prev"))
	}
	return nil
}

// sameFileBytes reports whether a and b hold identical bytes, comparing
// SHA-256 hashes. Either error (missing, unreadable) reads as not-same:
// the caller then takes the normal install path, which surfaces its own
// error, while a hash match is the only proof a rerun already converged.
func sameFileBytes(a, b string) bool {
	ha, err := github.FileSHA256(a)
	if err != nil {
		return false
	}
	hb, err := github.FileSHA256(b)
	return err == nil && ha == hb
}

// refuseSymlinkDst refuses when dst or dst+".prev" is a symlink: the
// update runs from a user-writable install dir, and a planted link there
// must not steer the .prev hardlink (os.Link follows a symlinked dst to
// its target inode, aliasing the victim as the rollback copy) or the
// same-bytes probe. dst itself is already EvalSymlinks-resolved for the
// running binary; a dst that became a link since (or a foreign dst in
// tests/other callers) is refused rather than followed. A symlinked dir
// component is the operator's own install layout and stays allowed;
// only the final components are judged.
func refuseSymlinkDst(dst string) error {
	for _, p := range []string{dst, dst + ".prev"} {
		li, err := os.Lstat(p)
		if err == nil && li.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink; refusing self-update through it (replace the link with the real binary)", textbound.DisplayPath(p))
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// replaceFileAt copies src next to dst and renames it over dst, so dst is never half-written.
// The replaced binary is kept at dst+".prev" for local rollback (see below);
// the returned bool reports whether that rollback copy exists, so the caller
// never promises a .prev the link failed to create.
// Windows cannot rename over a running executable (the file is locked) and
// has no directory Sync, so the rename+fsync contract cannot hold there;
// refuse before touching dst instead of failing mid-replace with a raw
// locked-file error. update already assumes a POSIX host (see README).
// A zero now falls back to the wall clock (PruneStaleTempsAt).
func replaceFileAt(src, dst string, now time.Time) (bool, error) {
	if runtime.GOOS == "windows" {
		return false, fmt.Errorf("self-update is not supported on Windows; download the release manually")
	}
	if err := refuseSymlinkDst(dst); err != nil {
		return false, err
	}
	in, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer in.Close()
	// Sweep update temps stranded by a killed update (the deferred
	// Remove below never ran); each is a whole release binary beside
	// the installed one.
	textbound.PruneStaleTempsAt(filepath.Dir(dst), ".sortie-update-*", textbound.StaleTempMaxAge, now)
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".sortie-update-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	if _, err := io.Copy(tmp, in); err != nil {
		cerr := tmp.Close()
		return false, errors.Join(err, cerr)
	}
	if err := tmp.Chmod(0o755); err != nil {
		cerr := tmp.Close()
		return false, errors.Join(err, cerr)
	}
	// Flush before the rename, and fsync the directory after it: without
	// both a power loss can roll the rename back to a truncated or absent
	// binary ("text file busy"-free but unbootable). The temp copy is
	// expendable; dst only changes once the new bytes are durable.
	if err := tmp.Sync(); err != nil {
		cerr := tmp.Close()
		return false, errors.Join(err, cerr)
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	// Keep the replaced binary as dst+".prev" (one generation, replaced
	// each update): a bad release is then rolled back locally by renaming
	// it back, with no re-download and no window where dst is absent or
	// half-written. The hard link is made and the directory fsynced
	// before the rename installs the new binary, so a crash cannot
	// leave dst at the new release with .prev rolled back to absent or
	// stale — the rollback copy must be durable before it is relied on.
	// A link failure therefore fails closed (dst intact) rather than
	// installing with no rollback copy; cross-device is impossible
	// here (same dir). The stale .prev from an earlier update must not
	// survive as a false promise, so remove it first — unless dst
	// already holds exactly tmp's (src's) bytes: a rerun of the same
	// update converged on the first run, and re-linking would overwrite
	// .prev (the pre-update rollback copy) with the new binary itself.
	// The verbatim temp is then discarded by the deferred Remove,
	// leaving dst and .prev untouched.
	if sameFileBytes(dst, tmp.Name()) {
		if _, err := os.Stat(dst + ".prev"); err == nil {
			return true, nil
		}
		return false, nil
	}
	// A Remove failure other than "already gone" is not best-effort: the
	// stale .prev would survive beside the new binary and later read as
	// the rollback for this update (it holds an older generation), so
	// fail before the rename, leaving dst intact.
	if err := os.Remove(dst + ".prev"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := os.Link(dst, dst+".prev"); err != nil {
		return false, fmt.Errorf("keep previous binary %s: %w", textbound.DisplayPath(dst+".prev"), textbound.RedactFSErr(err))
	}
	if err := textbound.SyncDir(filepath.Dir(dst)); err != nil {
		return true, fmt.Errorf("sync dir %s: %w", textbound.DisplayPath(filepath.Dir(dst)), textbound.RedactFSErr(err))
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return true, err
	}
	if err := textbound.SyncDir(filepath.Dir(dst)); err != nil {
		return true, fmt.Errorf("sync dir %s: %w", textbound.DisplayPath(filepath.Dir(dst)), textbound.RedactFSErr(err))
	}
	return true, nil
}

// olderThree reports whether tag is strictly older than vers for
// three-component a.b.c versions, so a build ahead of the latest release
// is never silently downgraded. An unparseable side (dev build, odd tag,
// or a tag with other than three components) is never older: update then
// falls back to its plain inequality check. The three-component rule is
// cli's self-update contract; version.Parse itself is variable-length.
func olderThree(tag, vers string) bool {
	pa, oka := version.Parse(tag)
	pb, okb := version.Parse(vers)
	if !oka || !okb || len(pa) != 3 || len(pb) != 3 {
		return false
	}
	return version.Compare(pa, true, pb, true) == -1
}
