package media

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// keyWindow is how much of the start and of the end of a file goes into its key.
const keyWindow = 64 << 10

// Key returns the content key of a file: a hash of its size, its mtime and its
// first and last 64 KiB. It is cheap (two small reads whatever the size) and
// changes whenever the file is edited in place or replaced, which is all the
// cache needs. r must hold size bytes.
func Key(r io.ReaderAt, size int64, mtime time.Time) (string, error) {
	h := sha256.New()
	var hdr [16]byte
	binary.BigEndian.PutUint64(hdr[:8], uint64(size))
	binary.BigEndian.PutUint64(hdr[8:], uint64(mtime.UnixNano()))
	h.Write(hdr[:])
	n := int64(keyWindow)
	if size < n {
		n = size
	}
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, 0); err != nil && !(err == io.EOF && int64(len(buf)) <= size) {
		return "", fmt.Errorf("read head: %w", err)
	}
	h.Write(buf)
	if size > n { // a distinct tail
		tail := n
		if size-n < tail {
			tail = size - n
		}
		buf = buf[:tail]
		if _, err := r.ReadAt(buf, size-tail); err != nil && err != io.EOF {
			return "", fmt.Errorf("read tail: %w", err)
		}
		h.Write(buf)
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

// Cache is the store of the derivatives (thumbnails) of the media of every
// space. It lives in the state directory, never inside a space, is shared by all
// spaces and can be deleted at any time: what is missing gets regenerated.
//
// Layout: <dir>/<key[0:2]>/<key>-g.webp (g = grid thumbnail, l = large; a rotation is appended: -g90.webp).
type Cache struct{ dir string }

// NewCache returns the cache rooted at <stateDir>/cache/thumbs.
func NewCache(stateDir string) *Cache {
	return &Cache{dir: filepath.Join(stateDir, "cache", "thumbs")}
}

func validKey(k string) bool {
	if len(k) < 8 {
		return false
	}
	for _, c := range k {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Variant selects one derivative of a content key: the grid thumbnail or the large one, with the user's
// rotation applied (0, 90, 180 or 270 degrees clockwise). Every variant has its own cache file, so a rotation
// never overwrites what was cached for another one.
type Variant struct {
	Large    bool
	Rotation int
}

// suffix is the part of the file name that follows the key: "g", "l", "g90", "l270"...
func (v Variant) suffix() string {
	s := "g"
	if v.Large {
		s = "l"
	}
	if v.Rotation != 0 {
		s += strconv.Itoa(v.Rotation)
	}
	return s
}

// tag is the identity of a variant in the work queue.
func (v Variant) tag() string { return v.suffix() }

// PathFor returns where the derivative of a content key is (or will be) stored.
func (c *Cache) PathFor(key string, v Variant) string {
	return filepath.Join(c.dir, key[:2], key+"-"+v.suffix()+".webp")
}

// Path returns where the grid thumbnail of a content key (not rotated) is (or will be) stored.
func (c *Cache) Path(key string) string { return c.PathFor(key, Variant{}) }

// HasFor reports whether the derivative of the key is cached.
func (c *Cache) HasFor(key string, v Variant) bool {
	if !validKey(key) {
		return false
	}
	fi, err := os.Stat(c.PathFor(key, v))
	return err == nil && fi.Mode().IsRegular() && fi.Size() > 0
}

// Has reports whether the grid thumbnail of the key (not rotated) is cached.
func (c *Cache) Has(key string) bool { return c.HasFor(key, Variant{}) }

// tempPathFor returns a unique temporary file name next to the final one (same
// directory, so that the final rename is atomic).
func (c *Cache) tempPathFor(key string, v Variant) (string, error) {
	dir := filepath.Join(c.dir, key[:2])
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("create cache dir: %w", err)
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(dir, key+"-"+v.suffix()+"."+hex.EncodeToString(b[:])+".tmp.webp"), nil
}

func (c *Cache) tempPath(key string) (string, error) { return c.tempPathFor(key, Variant{}) }

// Sweep removes the temporary files that a crash left behind (older than an hour).
func (c *Cache) Sweep() {
	cutoff := time.Now().Add(-time.Hour)
	// Removals go through an os.Root so that a path swapped for a link during the walk cannot reach outside the cache.
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return
	}
	defer root.Close()
	_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(d.Name(), ".tmp.") {
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.ModTime().Before(cutoff) {
			_ = root.Remove(p)
		}
		return nil
	})
}
