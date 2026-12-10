// Package local implements the StorageDriver on a local directory, in native
// layout: logical paths mirror the on-disk tree exactly.
package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// Driver is a native-layout driver rooted at a directory.
type Driver struct {
	root string // absolute, symlinks resolved

	// mu serializes the "check that the target does not exist, then rename"
	// sequences of Import, Rename and Mkdir inside this process.
	mu sync.Mutex

	rename func(oldpath, newpath string) error // os.Rename; replaceable in tests
}

var _ storage.Driver = (*Driver)(nil)

// New creates a driver rooted at root, which must be an existing directory.
func New(root string) (*Driver, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("local: resolve root: %w", err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, mapErr("open root", root, err)
	}
	fi, err := os.Stat(real)
	if err != nil {
		return nil, mapErr("open root", root, err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("local: root %q is not a directory: %w", root, domain.ErrInvalid)
	}
	return &Driver{root: real, rename: os.Rename}, nil
}

// Factory builds drivers for spaces of driver "local" and layout "native".
func Factory(s domain.Space) (storage.Driver, error) {
	if s.Driver != domain.DriverLocal {
		return nil, fmt.Errorf("unsupported driver %q: %w", s.Driver, domain.ErrInvalid)
	}
	if s.Layout != domain.LayoutNative {
		return nil, fmt.Errorf("unsupported layout %q: %w", s.Layout, domain.ErrInvalid)
	}
	return New(s.Root)
}

// Capabilities implements storage.Driver.
func (d *Driver) Capabilities() storage.Caps {
	return storage.Caps{AtomicRename: true, Range: true, StableIDs: true}
}

// LocalPath implements storage.LocalPather.
func (d *Driver) LocalPath(p string) (string, error) {
	full, _, err := d.resolve(p)
	return full, err
}

// FileID implements storage.Driver.
func (d *Driver) FileID(ctx context.Context, p string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Called once per scanned entry, with paths that came from this driver's own
	// listings: validate the path but skip the costly symlink resolution. Only an
	// identity number is read, never content.
	logical, err := clean(p)
	if err != nil {
		return "", err
	}
	full := filepath.Join(d.root, filepath.FromSlash(logical))
	fi, err := os.Stat(full)
	if err != nil {
		return "", mapErr("file id", p, err)
	}
	return fileID(full, fi), nil
}

// FSID implements storage.Driver: the device id (Unix) or volume serial
// (Windows) of the root directory. It fails when the root is gone.
func (d *Driver) FSID(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	id, err := fsID(d.root)
	if err != nil {
		return "", mapErr("filesystem id", d.root, err)
	}
	return id, nil
}

// ReadOnly implements storage.ReadOnlyReporter: it reports whether the root is
// on a filesystem mounted read-only, without writing anything.
func (d *Driver) ReadOnly(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	ro, err := readOnlyFS(d.root)
	if err != nil {
		return false, mapErr("read-only check", d.root, err)
	}
	return ro, nil
}

// mapWriteErr is mapErr for operations that change the disk: a read-only
// filesystem (EROFS) or a refused write (EACCES/EPERM) becomes domain.ErrReadOnly.
func mapWriteErr(op, p string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("local: %s %q: permission denied: %w", op, p, domain.ErrReadOnly)
	}
	return mapErr(op, p, err)
}

func mapErr(op, p string, err error) error {
	switch {
	case errors.Is(err, syscall.EROFS):
		return fmt.Errorf("local: %s %q: read-only file system: %w", op, p, domain.ErrReadOnly)
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("local: %s %q: %w", op, p, domain.ErrNotFound)
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("local: %s %q: %w", op, p, domain.ErrNameTaken)
	default:
		return fmt.Errorf("local: %s %q: %w", op, p, err)
	}
}

// clean validates a logical path and returns its normalized form ("" = root).
func clean(p string) (string, error) {
	if p == "" || p == "." {
		return "", nil
	}
	bad := func(why string) (string, error) {
		return "", fmt.Errorf("%w: %s: %q", storage.ErrInvalidPath, why, p)
	}
	if strings.ContainsRune(p, 0) {
		return bad("NUL byte")
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || filepath.VolumeName(p) != "" {
		return bad("absolute path")
	}
	if runtime.GOOS == "windows" && strings.ContainsAny(p, `\:`) {
		return bad("reserved character")
	}
	for _, el := range strings.Split(p, "/") {
		if el == ".." {
			return bad("parent element")
		}
		if strings.HasPrefix(el, storage.TempPrefix) {
			return bad("reserved name")
		}
	}
	c := path.Clean(p)
	if c == "." {
		return "", nil
	}
	return c, nil
}

// within reports whether the resolved path real is the root or inside it.
func (d *Driver) within(real string) bool {
	rel, err := filepath.Rel(d.root, real)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve maps a logical path to an OS path, rejecting anything that would
// leave the root, symlinks included. The deepest existing ancestor is resolved
// so that paths about to be created are checked too.
func (d *Driver) resolve(p string) (full, logical string, err error) {
	logical, err = clean(p)
	if err != nil {
		return "", "", err
	}
	full = filepath.Join(d.root, filepath.FromSlash(logical))
	probe := full
	for {
		real, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if !d.within(real) {
				return "", "", fmt.Errorf("%w: escapes root: %q", storage.ErrInvalidPath, p)
			}
			return full, logical, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", "", mapErr("resolve", p, err)
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return full, logical, nil
		}
		probe = parent
	}
}

func objectOf(logical string, fi fs.FileInfo) storage.Object {
	return storage.Object{
		Path:    logical,
		Name:    fi.Name(),
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
		IsDir:   fi.IsDir(),
	}
}

// Stat implements storage.Driver.
func (d *Driver) Stat(ctx context.Context, p string) (storage.Object, error) {
	if err := ctx.Err(); err != nil {
		return storage.Object{}, err
	}
	full, logical, err := d.resolve(p)
	if err != nil {
		return storage.Object{}, err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return storage.Object{}, mapErr("stat", p, err)
	}
	o := objectOf(logical, fi)
	o.FileID = fileID(full, fi)
	if logical == "" {
		o.Name = ""
	}
	return o, nil
}

// entries lists a directory, hiding temporary files and anything that is not
// a regular file or a directory. Symlinks are followed only when they point to
// a regular file inside the root; symlinked directories are skipped (cycle
// protection).
func (d *Driver) entries(full, logical string) ([]storage.Object, error) {
	des, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	out := make([]storage.Object, 0, len(des))
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, storage.TempPrefix) {
			continue
		}
		child := path.Join(logical, name)
		switch t := de.Type(); {
		case t.IsDir():
			fi, err := de.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return nil, err
			}
			o := objectOf(child, fi)
			o.FileID = cheapFileID(fi)
			out = append(out, o)
		case t.IsRegular():
			fi, err := de.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return nil, err
			}
			o := objectOf(child, fi)
			o.FileID = cheapFileID(fi)
			out = append(out, o)
		case t&fs.ModeSymlink != 0:
			real, err := filepath.EvalSymlinks(filepath.Join(full, name))
			if err != nil || !d.within(real) {
				continue
			}
			fi, err := os.Stat(real)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			o := objectOf(child, fi)
			o.Name = name
			o.FileID = cheapFileID(fi)
			out = append(out, o)
		}
	}
	return out, nil
}

// List implements storage.Driver. The local driver returns everything in one page.
func (d *Driver) List(ctx context.Context, p, cursor string) ([]storage.Object, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if cursor != "" {
		return nil, "", nil
	}
	full, logical, err := d.resolve(p)
	if err != nil {
		return nil, "", err
	}
	objs, err := d.entries(full, logical)
	if err != nil {
		return nil, "", mapErr("list", p, err)
	}
	return objs, "", nil
}

// Walk implements storage.Driver.
func (d *Driver) Walk(ctx context.Context, root string, fn storage.WalkFunc) error {
	full, logical, err := d.resolve(root)
	if err != nil {
		return err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return mapErr("walk", root, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("local: walk %q: not a directory: %w", root, domain.ErrInvalid)
	}
	return d.walk(ctx, full, logical, fn)
}

func (d *Driver) walk(ctx context.Context, full, logical string, fn storage.WalkFunc) error {
	objs, err := d.entries(full, logical)
	if err != nil {
		return mapErr("walk", logical, err)
	}
	for _, o := range objs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(o); err != nil {
			if errors.Is(err, storage.SkipDir) {
				continue
			}
			return err
		}
		if o.IsDir {
			if err := d.walk(ctx, filepath.Join(full, o.Name), o.Path, fn); err != nil {
				return err
			}
		}
	}
	return nil
}

// Open implements storage.Driver.
func (d *Driver) Open(ctx context.Context, p string) (storage.File, storage.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, storage.Object{}, err
	}
	full, logical, err := d.resolve(p)
	if err != nil {
		return nil, storage.Object{}, err
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, storage.Object{}, mapErr("open", p, err)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, storage.Object{}, mapErr("open", p, err)
	}
	if fi.IsDir() {
		f.Close()
		return nil, storage.Object{}, fmt.Errorf("local: open %q: is a directory: %w", p, domain.ErrInvalid)
	}
	return f, objectOf(logical, fi), nil
}

type limited struct {
	io.Reader
	io.Closer
}

// OpenRange implements storage.Driver.
func (d *Driver) OpenRange(ctx context.Context, p string, offset, length int64) (io.ReadCloser, error) {
	if offset < 0 {
		return nil, fmt.Errorf("local: negative offset: %w", domain.ErrInvalid)
	}
	f, _, err := d.Open(ctx, p)
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		f.Close()
		return nil, mapErr("seek", p, err)
	}
	if length < 0 {
		return f, nil
	}
	return limited{Reader: io.LimitReader(f, length), Closer: f}, nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// target resolves a path that must not be the root.
func (d *Driver) target(p string) (full, logical string, err error) {
	full, logical, err = d.resolve(p)
	if err != nil {
		return "", "", err
	}
	if logical == "" {
		return "", "", fmt.Errorf("%w: the root cannot be the target: %q", storage.ErrInvalidPath, p)
	}
	return full, logical, nil
}

func (d *Driver) requireDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return mapErr("parent", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("local: parent %q is not a directory: %w", dir, domain.ErrInvalid)
	}
	return nil
}

// writeTemp copies r into a new temporary file in dir and fsyncs it. The
// caller owns the returned file name (and must remove it on failure).
func writeTemp(ctx context.Context, dir string, r io.Reader, size int64) (string, int64, error) {
	tmp, err := os.CreateTemp(dir, storage.TempPrefix+"*")
	if err != nil {
		return "", 0, mapWriteErr("create temp", dir, err)
	}
	name := tmp.Name()
	fail := func(err error) (string, int64, error) {
		tmp.Close()
		os.Remove(name)
		return "", 0, err
	}
	n, err := io.Copy(tmp, ctxReader{ctx, r})
	if err != nil {
		return fail(fmt.Errorf("local: write: %w", err))
	}
	if size >= 0 && n != size {
		return fail(fmt.Errorf("local: wrote %d bytes, expected %d: %w", n, size, io.ErrUnexpectedEOF))
	}
	_ = tmp.Chmod(0o644)
	if err := tmp.Sync(); err != nil {
		return fail(fmt.Errorf("local: fsync: %w", err))
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return "", 0, fmt.Errorf("local: close: %w", err)
	}
	return name, n, nil
}

// syncDir fsyncs a directory so that a rename inside it is durable. It is
// best effort: not every platform or filesystem supports it.
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = f.Sync()
	f.Close()
}

// Create implements storage.Driver.
func (d *Driver) Create(ctx context.Context, p string, r io.Reader, size int64) (storage.Object, error) {
	full, logical, err := d.target(p)
	if err != nil {
		return storage.Object{}, err
	}
	dir := filepath.Dir(full)
	if err := d.requireDir(dir); err != nil {
		return storage.Object{}, err
	}
	tmp, _, err := writeTemp(ctx, dir, r, size)
	if err != nil {
		return storage.Object{}, err
	}
	if err := d.rename(tmp, full); err != nil {
		os.Remove(tmp)
		return storage.Object{}, mapWriteErr("rename", p, err)
	}
	syncDir(dir)
	return d.statFull(full, logical)
}

func (d *Driver) statFull(full, logical string) (storage.Object, error) {
	fi, err := os.Stat(full)
	if err != nil {
		return storage.Object{}, mapErr("stat", logical, err)
	}
	o := objectOf(logical, fi)
	o.FileID = fileID(full, fi)
	return o, nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// Import implements storage.Driver.
func (d *Driver) Import(ctx context.Context, p, src string) (storage.Object, error) {
	full, logical, err := d.target(p)
	if err != nil {
		return storage.Object{}, err
	}
	si, err := os.Stat(src)
	if err != nil {
		return storage.Object{}, mapErr("import source", src, err)
	}
	if !si.Mode().IsRegular() {
		return storage.Object{}, fmt.Errorf("local: import source %q is not a regular file: %w", src, domain.ErrInvalid)
	}
	dir := filepath.Dir(full)
	if err := d.requireDir(dir); err != nil {
		return storage.Object{}, err
	}

	// Fast path: same volume, a single atomic rename.
	d.mu.Lock()
	if exists(full) {
		d.mu.Unlock()
		return storage.Object{}, fmt.Errorf("local: import %q: %w", p, domain.ErrNameTaken)
	}
	err = d.rename(src, full)
	d.mu.Unlock()
	if err == nil {
		syncDir(dir)
		return d.statFull(full, logical)
	}

	// Slow path (typically a different volume): copy, fsync, rename.
	in, err := os.Open(src)
	if err != nil {
		return storage.Object{}, mapErr("import source", src, err)
	}
	defer in.Close()
	tmp, _, err := writeTemp(ctx, dir, in, si.Size())
	if err != nil {
		return storage.Object{}, err
	}
	d.mu.Lock()
	if exists(full) {
		d.mu.Unlock()
		os.Remove(tmp)
		return storage.Object{}, fmt.Errorf("local: import %q: %w", p, domain.ErrNameTaken)
	}
	err = d.rename(tmp, full)
	d.mu.Unlock()
	if err != nil {
		os.Remove(tmp)
		return storage.Object{}, mapWriteErr("rename", p, err)
	}
	syncDir(dir)
	in.Close()
	_ = os.Remove(src) // best effort: the data is safely in place
	return d.statFull(full, logical)
}

// Mkdir implements storage.Driver.
func (d *Driver) Mkdir(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, _, err := d.target(p)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := os.Mkdir(full, 0o755); err != nil {
		return mapWriteErr("mkdir", p, err)
	}
	syncDir(filepath.Dir(full))
	return nil
}

// Rename implements storage.Driver.
func (d *Driver) Rename(ctx context.Context, from, to string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ffull, _, err := d.target(from)
	if err != nil {
		return err
	}
	tfull, _, err := d.target(to)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !exists(ffull) {
		return fmt.Errorf("local: rename %q: %w", from, domain.ErrNotFound)
	}
	if exists(tfull) {
		if !isCaseOnlyRename(ffull, tfull) {
			return fmt.Errorf("local: rename to %q: %w", to, domain.ErrNameTaken)
		}
		// Same entry under another capitalization (case-insensitive filesystem): a
		// direct rename may be a no-op there, so go through a temporary name.
		tmp := filepath.Join(filepath.Dir(tfull), fmt.Sprintf("%srename-%d", storage.TempPrefix, time.Now().UnixNano()))
		if err := d.rename(ffull, tmp); err != nil {
			return mapWriteErr("rename", from, err)
		}
		if err := d.rename(tmp, tfull); err != nil {
			_ = d.rename(tmp, ffull) // best effort rollback
			return mapWriteErr("rename", from, err)
		}
		syncDir(filepath.Dir(tfull))
		return nil
	}
	if err := d.rename(ffull, tfull); err != nil {
		return mapWriteErr("rename", from, err)
	}
	syncDir(filepath.Dir(tfull))
	return nil
}

// isCaseOnlyRename reports whether from and to are the very same directory
// entry spelled with another capitalization, which only happens on a
// case-insensitive filesystem. Two distinct entries (including hard links) are
// both listed by the directory, so they never qualify.
func isCaseOnlyRename(from, to string) bool {
	dir := filepath.Dir(from)
	fb, tb := filepath.Base(from), filepath.Base(to)
	if dir != filepath.Dir(to) || fb == tb || !strings.EqualFold(fb, tb) {
		return false
	}
	fi, err1 := os.Lstat(from)
	ti, err2 := os.Lstat(to)
	if err1 != nil || err2 != nil || !os.SameFile(fi, ti) {
		return false
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	var hasFrom, hasTo bool
	for _, de := range des {
		hasFrom = hasFrom || de.Name() == fb
		hasTo = hasTo || de.Name() == tb
	}
	return hasFrom != hasTo
}

// Remove implements storage.Driver.
func (d *Driver) Remove(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, _, err := d.target(p)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil {
		return mapWriteErr("remove", p, err)
	}
	syncDir(filepath.Dir(full))
	return nil
}
