package scan

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strconv"

	"github.com/zeebo/xxh3"

	"e-drive/internal/storage"
)

// quickHashChunk is the amount of data hashed at each end of a file.
const quickHashChunk = 64 << 10

// QuickHash is a cheap content fingerprint used to recognize a moved file when
// the filesystem gives no stable identity: xxh3 of the first and last 64 KiB
// (the whole file when it is smaller than 128 KiB) and of the size.
func QuickHash(ctx context.Context, drv storage.Driver, p string, size int64) (string, error) {
	h := xxh3.New()
	var sz [8]byte
	binary.LittleEndian.PutUint64(sz[:], uint64(size))
	_, _ = h.Write(sz[:])
	part := func(offset, length int64) error {
		rc, err := drv.OpenRange(ctx, p, offset, length)
		if err != nil {
			return err
		}
		defer rc.Close()
		n, err := io.Copy(h, rc)
		if err != nil {
			return err
		}
		if n != length {
			return fmt.Errorf("quick hash %q: file changed while reading: %w", p, io.ErrUnexpectedEOF)
		}
		return nil
	}
	if size <= 2*quickHashChunk {
		if err := part(0, size); err != nil {
			return "", err
		}
	} else {
		if err := part(0, quickHashChunk); err != nil {
			return "", err
		}
		if err := part(size-quickHashChunk, quickHashChunk); err != nil {
			return "", err
		}
	}
	return strconv.FormatUint(h.Sum64(), 16), nil
}
