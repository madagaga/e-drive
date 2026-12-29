package dedup

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"

	"lukechampine.com/blake3"

	"e-drive/internal/storage"
)

// hashBufSize is the read buffer of the full-file hash. Files are always streamed through a buffer of this size:
// nothing is ever loaded whole.
const hashBufSize = 128 << 10

// ErrChanged is returned when a file does not have the size it had when it was indexed (it changed while being
// read, or since the last scan).
var ErrChanged = errors.New("file changed")

var bufPool = sync.Pool{New: func() any { b := make([]byte, hashBufSize); return &b }}

// ContentHash returns the hex BLAKE3 of the whole file at p, streamed through a bounded buffer. size is the size
// the index has: a file that turns out to have another length is refused with ErrChanged.
func ContentHash(ctx context.Context, drv storage.Driver, p string, size int64) (string, error) {
	sum, err := ContentSum(ctx, drv, p, size)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum[:]), nil
}

// ContentSum is ContentHash as the raw 32 bytes.
func ContentSum(ctx context.Context, drv storage.Driver, p string, size int64) ([32]byte, error) {
	return ContentSumPaced(ctx, drv, p, size, func(ctx context.Context) error { return ctx.Err() })
}

// ContentSumPaced is ContentSum for background work: wait is called before every read (128 KiB) and may block to
// leave the disk to something more urgent. It must return the error of ctx once it is done.
func ContentSumPaced(ctx context.Context, drv storage.Driver, p string, size int64, wait func(context.Context) error) (sum [32]byte, err error) {
	rc, err := drv.OpenRange(ctx, p, 0, -1)
	if err != nil {
		return sum, err
	}
	defer rc.Close()
	h := blake3.New(32, nil)
	bp := bufPool.Get().(*[]byte)
	defer bufPool.Put(bp)
	buf := *bp
	var total int64
	for {
		if err := wait(ctx); err != nil {
			return sum, err
		}
		n, err := rc.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
			total += int64(n)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return sum, fmt.Errorf("read %q: %w", p, err)
		}
	}
	if total != size {
		return sum, fmt.Errorf("%q has %d bytes, expected %d: %w", p, total, size, ErrChanged)
	}
	h.Sum(sum[:0])
	return sum, nil
}
