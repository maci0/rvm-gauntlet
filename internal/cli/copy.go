package cli

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

type transfer struct{ local, remote string }

func transferSpec(spec string, down bool) (transfer, error) {
	left, right, ok := strings.Cut(spec, ":")
	if down {
		left, right = right, left
	}
	if !ok || left == "" || right == "" || textbound.HasControl(spec) {
		return transfer{}, usageErrf("expected LOCAL:REMOTE for upload or REMOTE:LOCAL for download")
	}
	return transfer{left, right}, nil
}

func (a *App) cp(ctx context.Context, args []string) error {
	recursive := false
	if first(args) == "-r" {
		recursive = true
		args = args[1:]
	}
	args = stripDoubleDash(args)
	if len(args) != 2 {
		return usageErrf("cp needs SOURCE and DESTINATION")
	}
	endpoint := func(x string) (string, string, bool) {
		id, p, ok := strings.Cut(x, ":")
		return id, p, ok && filepath.VolumeName(x) == "" && (session.ValidID(id) || session.ValidName(id))
	}
	id, r, down := endpoint(args[0])
	dest, d, up := endpoint(args[1])
	if down == up {
		return usageErrf("specify exactly one remote path as ID:PATH")
	}
	local := args[1]
	if up {
		id, r, local = dest, d, args[0]
	}
	if r == "" || local == "" || textbound.HasControl(r) {
		return usageErrf("cp needs nonempty paths without control characters")
	}
	if down && os.IsPathSeparator(local[len(local)-1]) {
		base := path.Base(r)
		if !filepath.IsLocal(base) || strings.Contains(base, "\\") {
			return usageErrf("invalid source basename")
		}
		local = filepath.Join(local, base)
	}
	if up && strings.HasSuffix(r, "/") {
		r = path.Join(r, filepath.Base(local))
	}
	s, err := a.resolve(ctx, id)
	if err != nil {
		return err
	}
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		return err
	}
	defer v.Close()
	if err = copyPath(ctx, v, transfer{local, r}, down, recursive); err != nil {
		return err
	}
	if a.json {
		return a.emit(map[string]string{"id": s.ID})
	}
	return nil
}

func pack(ctx context.Context, w io.Writer, src string, recursive bool) error {
	tw := tar.NewWriter(w)
	err := filepath.WalkDir(src, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if e.IsDir() && !recursive {
			return usageErrf("use cp -r for a directory")
		}
		if !e.IsDir() && !info.Mode().IsRegular() {
			return errors.New("only regular files and directories can be copied")
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		h := &tar.Header{Name: path.Join("data", filepath.ToSlash(rel)), Mode: 0600, Typeflag: tar.TypeReg, Size: info.Size()}
		if e.IsDir() {
			h.Mode = 0700
			h.Typeflag = tar.TypeDir
			h.Size = 0
		} else if info.Mode()&0100 != 0 {
			h.Mode = 0700
		}
		if err = tw.WriteHeader(h); err != nil || e.IsDir() {
			return err
		}
		f, err := textbound.OpenNoFollowRegular(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(tw, f)
		return errors.Join(err, f.Close())
	})
	return errors.Join(err, tw.Close())
}

func unpack(ctx context.Context, r io.Reader, dir, base string, recursive bool) error {
	tr := tar.NewReader(r)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(h.Name, "/")
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || (name != base && !strings.HasPrefix(name, base+"/")) || !filepath.IsLocal(name) {
			return errors.New("unexpected archive path")
		}
		dst := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if !recursive {
				return usageErrf("use cp -r for a directory")
			}
			if err = os.Mkdir(dst, 0700); err != nil {
				return err
			}
		case tar.TypeReg:
			mode := os.FileMode(0600) | os.FileMode(h.Mode&0100)
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
				return err
			}
		default:
			return errors.New("refusing non-regular archive member")
		}
	}
}

func copyPath(ctx context.Context, v *vm.VM, t transfer, down, recursive bool) error {
	p := path.Clean(t.remote)
	if p == "." || p == ".." || p == "/" || p == "~" || path.Base(p) == ".." {
		return usageErrf("specify a remote file or subdirectory")
	}
	if !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "~/") {
		p = "./" + p
	}
	parent := path.Dir(p)
	stage := "/tmp/.sortie-" + rand.Text()
	if !down {
		stage = parent + "/.sortie-" + rand.Text()
	}
	q := remote.Path(stage)
	cmd := "umask 077; "
	if !down {
		cmd += "mkdir -p " + remote.Path(parent) + " && "
	}
	if err := v.RunCtx(ctx, cmd+"mkdir "+q, nil, nil, nil); err != nil {
		return fmt.Errorf("create transfer directory: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = v.RunCtx(cleanup, "rm -rf "+q, nil, nil, nil)
	}()
	f, err := os.CreateTemp("", "sortie-copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	w := io.MultiWriter(f, sum)
	if !down {
		if err = pack(ctx, w, t.local, recursive); err != nil {
			return err
		}
		if err = v.UploadVerifiedCtx(ctx, f.Name(), stage+"/archive", 0600, fmt.Sprintf("%x", sum.Sum(nil))); err != nil {
			return err
		}
		dst := remote.Path(p)
		cmd = "tar -xf " + q + "/archive -C " + q + " && test ! -e " + dst + " && test ! -L " + dst + " && mv -nT " + q + "/data " + dst + " && test ! -e " + q + "/data"
		if err = v.RunCtx(ctx, cmd, nil, nil, nil); err != nil {
			return fmt.Errorf("publish upload (destination must be new, requires mv -nT): %w", err)
		}
		return nil
	}
	local := filepath.Clean(t.local)
	if err = os.MkdirAll(filepath.Dir(local), 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(local), ".sortie-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := q + "/archive"
	digest, err := v.OutputCtx(ctx, "tar -cf "+archive+" -C "+remote.Path(parent)+" -- "+remote.Quote(path.Base(p))+" && { if command -v sha256sum >/dev/null; then sha256sum; else shasum -a 256; fi; } < "+archive)
	if err != nil {
		return err
	}
	// Open the archive before unlinking it so a broken stream leaves no remote copy.
	if err = v.RunCtx(ctx, "(rm "+archive+" && rmdir "+q+" && cat) < "+archive, nil, w, nil); err != nil {
		return err
	}
	if first(strings.Fields(digest)) != fmt.Sprintf("%x", sum.Sum(nil)) {
		return errors.New("download checksum mismatch")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err = unpack(ctx, f, tmp, path.Base(p), recursive); err != nil {
		return err
	}
	if _, err = os.Lstat(local); !errors.Is(err, os.ErrNotExist) {
		return errors.New("download destination must be new")
	}
	staged := filepath.Join(tmp, path.Base(p))
	info, err := os.Stat(staged)
	if err != nil {
		return err
	}
	if info.IsDir() {
		err = os.Rename(staged, local)
	} else {
		err = os.Link(staged, local)
	}
	if err != nil {
		return err
	}
	return textbound.SyncDir(filepath.Dir(local))
}
