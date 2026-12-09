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
	rc, err := drv.OpenRange(ctx, p, 0, -1)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	h := blake3.New(32, nil)
	bp := bufPool.Get().(*[]byte)
	defer bufPool.Put(bp)
	buf := *bp
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", err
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
			return "", fmt.Errorf("read %q: %w", p, err)
		}
	}
	if total != size {
		return "", fmt.Errorf("%q has %d bytes, expected %d: %w", p, total, size, ErrChanged)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
