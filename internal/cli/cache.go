package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/maci0/sortie/internal/github"
	"github.com/maci0/sortie/internal/textbound"
)

func init() {
	addCommand((*App).cache, "cache ls | cache prune [--yes]", "List cached release binaries or preview their removal.", "cache prune", "idempotent", []schemaArg{
		{Name: "ACTION", Type: "string", Enum: []string{"ls", "prune"}, Description: "list entries or preview pruning"},
		{Name: "--yes", Type: "boolean", Description: "remove the listed entries with prune"},
	}, str("action"), boolean("dry_run"), stringsField("entries"), stringsField("removed"))
}

func (a *App) cache(ctx context.Context, args []string) error {
	if anyHelpArg(args) {
		a.cmdHelp("cache")
		return nil
	}
	action := first(args)
	remove := len(args) == 2 && action == "prune" && args[1] == "--yes"
	if (action != "ls" && action != "prune") || (len(args) != 1 && !remove) {
		return usageErrf("expected cache ls or cache prune [--yes] (see sortie cache --help)")
	}
	dir, err := cacheDir()
	if err != nil {
		return err
	}
	result := struct {
		Action  string   `json:"action"`
		DryRun  bool     `json:"dry_run"`
		Entries []string `json:"entries"`
		Removed []string `json:"removed"`
	}{action, action == "prune" && !remove, []string{}, []string{}}
	err = scanReleaseCache(ctx, dir, func(tagDir *os.Root, binary, path string) error {
		result.Entries = append(result.Entries, path)
		if !remove {
			return nil
		}
		if err := tagDir.Remove(binary); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		result.Removed = append(result.Removed, path)
		return nil
	})
	if a.json {
		return errors.Join(err, a.emit(result))
	}
	if result.DryRun {
		fmt.Fprintln(a.Out, "Dry run. Use sortie cache prune --yes to remove these files.")
	}
	paths := result.Entries
	if remove {
		paths = result.Removed
	}
	for _, path := range paths {
		fmt.Fprintln(a.Out, path)
	}
	return err
}

func scanReleaseCache(ctx context.Context, dir string, visit func(*os.Root, string, string) error) error {
	return withCacheDir(nil, dir, func(root *os.Root) error {
		return withCacheDir(root, "releases", func(releases *os.Root) error {
			for _, asset := range []github.Asset{github.Gauntlet, github.Microagent, github.Self} {
				owner, repo, _ := strings.Cut(asset.Repo, "/")
				err := withCacheDir(releases, owner, func(ownerDir *os.Root) error {
					return withCacheDir(ownerDir, repo, func(repoDir *os.Root) error {
						return scanCachedRepo(ctx, repoDir, asset, visit)
					})
				})
				if err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func scanCachedRepo(ctx context.Context, repoDir *os.Root, asset github.Asset, visit func(*os.Root, string, string) error) error {
	entries, err := fs.ReadDir(repoDir.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		tag := entry.Name()
		if !entry.IsDir() || !cacheReleaseTag(tag) {
			continue
		}
		err := withCacheDir(repoDir, tag, func(tagDir *os.Root) error {
			binary := asset.Binary(tag)
			info, err := tagDir.Lstat(binary)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			path := strings.Join([]string{"releases", asset.Repo, tag, binary}, "/")
			return visit(tagDir, binary, path)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Pin each directory after checking its identity so a link cannot redirect deletion.
func withCacheDir(parent *os.Root, name string, visit func(*os.Root) error) error {
	lstat, open := os.Lstat, os.OpenRoot
	if parent != nil {
		lstat, open = parent.Lstat, parent.OpenRoot
	}
	if parent == nil && !filepath.IsAbs(name) {
		return errors.New("cache directory must be absolute")
	}
	info, err := lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("cache path is not a directory: %s", textbound.DisplayPath(name))
	}
	root, err := open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) {
		return errors.New("cache directory changed during inspection")
	}
	return visit(root)
}

func cacheReleaseTag(tag string) bool {
	return len(tag) > 0 && len(tag) <= 64 && tag[0] != '.' && tag[0] != '-' && !strings.Contains(tag, "..") &&
		strings.Trim(tag, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-") == ""
}
