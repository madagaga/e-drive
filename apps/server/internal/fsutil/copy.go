// Package fsutil holds small filesystem helpers shared by the services. It depends on nothing of the project.
package fsutil

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	// ChunkSize is how many bytes a file-to-file copy moves between two checks of the context. A file to file copy
	// is delegated to the kernel (copy_file_range, sendfile) where the platform allows it; the context is checked
	// between chunks, never inside one.
	ChunkSize = 64 << 20
	// bufSize is the size of the pooled buffer used when the kernel cannot do the copy.
	bufSize = 256 << 10
)

var bufPool = sync.Pool{New: func() any {
	b := make([]byte, bufSize)
	return &b
}}

// Copy copies src to dst until EOF and returns the number of bytes copied. When both are *os.File they must be
// passed as they are (not wrapped), so that the kernel does the copy; the context is then checked every ChunkSize
// bytes. Otherwise the copy goes through a pooled 256 KiB buffer and the context is checked at every read.
// progress, when not nil, is called after each chunk with the bytes just copied.
func Copy(ctx context.Context, dst io.Writer, src io.Reader, progress func(n int64)) (int64, error) {
	var total int64
	if sf, ok := src.(*os.File); ok {
		// copy_file_range only works within one filesystem: across two (the state on an SD card, the space on a
		// disk) Go would fall back to its own 32 KiB buffer. Use the pooled buffer below instead.
		if df, ok := dst.(*os.File); ok && sameDevice(sf, df) {
			for {
				if err := ctx.Err(); err != nil {
					return total, err
				}
				// A LimitedReader keeps the kernel path (os.File.ReadFrom recognizes it).
				n, err := io.CopyN(df, sf, ChunkSize)
				total += n
				if n > 0 && progress != nil {
					progress(n)
				}
				if errors.Is(err, io.EOF) {
					return total, nil
				}
				if err != nil {
					return total, err
				}
			}
		}
	}
	bp := bufPool.Get().(*[]byte)
	defer bufPool.Put(bp)
	buf := *bp
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		nr, rerr := io.ReadFull(src, buf) // fill the buffer: one large write instead of many small ones
		if errors.Is(rerr, io.ErrUnexpectedEOF) {
			rerr = io.EOF
		}
		if nr > 0 {
			nw, werr := dst.Write(buf[:nr])
			total += int64(nw)
			if nw > 0 && progress != nil {
				progress(int64(nw))
			}
			if werr != nil {
				return total, werr
			}
			if nw < nr {
				return total, io.ErrShortWrite
			}
		}
		if errors.Is(rerr, io.EOF) {
			return total, nil
		}
		if rerr != nil {
			return total, rerr
		}
	}
}

// Options tune CopyFile and CopyTree.
type Options struct {
	// Overwrite truncates an existing destination file; otherwise an existing destination is an error.
	Overwrite bool
	// Sync fsyncs every copied file before it is closed (needed before the original is removed).
	Sync bool
	// KeepMtime gives the copy the modification time of the source (best effort).
	KeepMtime bool
	// Progress is called with the bytes copied after each chunk.
	Progress func(n int64)
}

// CopyFile copies the regular file src to dst (the parent folder must exist). On failure the partial copy is left
// to the caller to remove.
func CopyFile(ctx context.Context, src, dst string, opt Options) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if opt.Overwrite {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	out, err := os.OpenFile(dst, flags, 0o640)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	if _, err = Copy(ctx, out, in, opt.Progress); err != nil {
		return err
	}
	if opt.Sync {
		if err = out.Sync(); err != nil {
			return err
		}
	}
	if opt.KeepMtime {
		_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	}
	return nil
}

// CopyTree copies a file or a folder recursively. Entries that are neither regular files nor folders (after
// following symlinks to files) are skipped. dst must not exist.
func CopyTree(ctx context.Context, src, dst string, opt Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		if err := os.Mkdir(dst, 0o750); err != nil {
			return err
		}
		des, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range des {
			if err := CopyTree(ctx, filepath.Join(src, de.Name()), filepath.Join(dst, de.Name()), opt); err != nil {
				return err
			}
		}
		return nil
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	return CopyFile(ctx, src, dst, opt)
}
