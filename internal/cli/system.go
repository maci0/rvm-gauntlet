package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/maci0/sortie/internal/session"
)

func init() {
	addCommand((*App).system, "system df | system orphans | system prune [--yes]",
		"Measure local Sortie storage, find artifacts without a session, or preview removal of cached release binaries.",
		"system prune", "idempotent", []schemaArg{
			{Name: "ACTION", Type: "string", Enum: []string{"df", "orphans", "prune"}, Description: "show disk usage, find local orphans, or prune disposable cache"},
			{Name: "--yes", Type: "boolean", Description: "confirm pruning of cached release binaries"},
		}, str("action"), boolean("dry_run"),
		schemaField{Name: "usage", Type: "array", Items: &schemaItems{Type: "object", Fields: []schemaField{str("category"), integer("files"), integer("bytes"), integer("reclaimable_bytes")}}},
		stringsField("orphans"), stringsField("entries"), stringsField("removed"))
}

type systemUsage struct {
	Category    string `json:"category"`
	Files       int    `json:"files"`
	Bytes       int64  `json:"bytes"`
	Reclaimable int64  `json:"reclaimable_bytes"`
}

type systemResult struct {
	Action  string        `json:"action"`
	DryRun  bool          `json:"dry_run"`
	Usage   []systemUsage `json:"usage"`
	Orphans []string      `json:"orphans"`
	Entries []string      `json:"entries"`
	Removed []string      `json:"removed"`
}

func (a *App) system(ctx context.Context, args []string) error {
	if anyHelpArg(args) {
		a.cmdHelp("system")
		return nil
	}
	action := first(args)
	confirmed := action == "prune" && len(args) == 2 && args[1] == "--yes"
	if (action != "df" && action != "orphans" && action != "prune") || (len(args) != 1 && !confirmed) {
		return usageErrf("expected system df, system orphans or system prune [--yes]")
	}
	cache, err := cacheDir()
	if err != nil {
		return err
	}
	result := systemResult{action, action == "prune" && !confirmed, []systemUsage{}, []string{}, []string{}, []string{}}
	switch action {
	case "prune":
		err = result.pruneReleases(ctx, cache, confirmed)
	case "df", "orphans":
		err = result.inventory(ctx, a.Store.Dir, cache)
	}
	if a.json {
		return errors.Join(err, a.emit(result))
	}
	return errors.Join(err, result.print(a.Out))
}

func (r *systemResult) pruneReleases(ctx context.Context, cache string, confirmed bool) error {
	planned := map[string]fs.FileInfo{}
	err := scanReleaseCache(ctx, cache, func(dir *os.Root, name, relative string) error {
		info, err := dir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			r.Entries = append(r.Entries, relative)
			planned[relative] = info
		}
		return nil
	})
	if err != nil || !confirmed {
		return err
	}
	return scanReleaseCache(ctx, cache, func(dir *os.Root, name, relative string) error {
		before, ok := planned[relative]
		if !ok {
			return nil
		}
		info, err := dir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !os.SameFile(before, info) || before.Size() != info.Size() || !before.ModTime().Equal(info.ModTime()) {
			return nil
		}
		if err := dir.Remove(name); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		r.Removed = append(r.Removed, relative)
		return nil
	})
}

func (r *systemResult) inventory(ctx context.Context, state, cache string) error {
	const releases = "release_cache"
	categories := []string{"sessions", "logs", "events", "supervisor", "nomad", "agy_cache", releases}
	usage := make(map[string]systemUsage, len(categories))
	tracked := map[string]bool{}
	type artifact struct{ path, id string }
	var artifacts []artifact
	addUsage := func(category string, size int64) {
		u := usage[category]
		u.Category = category
		u.Files++
		u.Bytes += size
		if category == releases {
			u.Reclaimable += size
		}
		usage[category] = u
	}
	visit := func(category, filename string, info fs.FileInfo) {
		if r.Action == "df" {
			addUsage(category, info.Size())
			return
		}
		id := filename
		switch category {
		case "logs", "agy_cache":
			id = strings.TrimSuffix(filename, path.Ext(filename))
		}
		if session.ValidID(id) {
			artifacts = append(artifacts, artifact{category + "/" + filename, id})
		}
	}
	err := withCacheDir(nil, state, func(root *os.Root) error {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			id, ok := strings.CutSuffix(entry.Name(), ".json")
			if !ok || !session.ValidID(id) {
				continue
			}
			tracked[id] = true
			if r.Action == "df" && entry.Type().IsRegular() {
				info, err := entry.Info()
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				if err != nil {
					return err
				}
				addUsage("sessions", info.Size())
			}
		}
		dirs := []string{"logs", "supervisor"}
		if r.Action == "df" {
			dirs = append(dirs, "events", "nomad")
		}
		for _, category := range dirs {
			err := scanSystemDir(ctx, root, category, r.Action == "df", func(filename string, info fs.FileInfo) {
				if r.Action == "orphans" && category == "logs" && path.Ext(filename) != ".log" && path.Ext(filename) != ".dropped" {
					return
				}
				visit(category, filename, info)
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = withCacheDir(nil, cache, func(root *os.Root) error {
		return scanSystemDir(ctx, root, "agy", false, func(filename string, info fs.FileInfo) {
			if path.Ext(filename) == ".log" {
				visit("agy_cache", filename, info)
			}
		})
	})
	if err != nil {
		return err
	}
	if r.Action == "orphans" {
		for _, artifact := range artifacts {
			if !tracked[artifact.id] {
				r.Orphans = append(r.Orphans, artifact.path)
			}
		}
		return nil
	}
	if err := scanReleaseCache(ctx, cache, func(dir *os.Root, name, _ string) error {
		info, err := dir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil && info.Mode().IsRegular() {
			addUsage(releases, info.Size())
		}
		return err
	}); err != nil {
		return err
	}
	for _, category := range categories {
		u := usage[category]
		u.Category = category
		r.Usage = append(r.Usage, u)
	}
	return nil
}

func scanSystemDir(ctx context.Context, root *os.Root, name string, recurse bool, visit func(string, fs.FileInfo)) error {
	return withCacheDir(root, name, func(dir *os.Root) error {
		return fs.WalkDir(dir.FS(), ".", func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				if file != "." && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if !recurse && file != "." && d.IsDir() {
				return fs.SkipDir
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err == nil && info.Mode().IsRegular() {
				visit(file, info)
			}
			return err
		})
	})
}

func (r *systemResult) print(out io.Writer) error {
	switch r.Action {
	case "df":
		if _, err := fmt.Fprintln(out, "CATEGORY FILES BYTES RECLAIMABLE_BYTES"); err != nil {
			return err
		}
		for _, u := range r.Usage {
			if _, err := fmt.Fprintln(out, u.Category, u.Files, u.Bytes, u.Reclaimable); err != nil {
				return err
			}
		}
		return nil
	case "orphans":
		_, err := fmt.Fprint(out, systemListing(r.Orphans))
		return err
	default:
		if r.DryRun {
			_, err := fmt.Fprint(out, "Dry run. Use sortie system prune --yes to remove these cached releases.\n", systemListing(r.Entries))
			return err
		}
		_, err := fmt.Fprint(out, systemListing(r.Removed))
		return err
	}
}

func systemListing(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, "\n") + "\n"
}
