package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"e-drive/internal/domain"
)

// DefaultMaxDownload is the largest file downloaded from an address (the announced and the real size).
const DefaultMaxDownload int64 = 256 << 30

// freeReserve is what a download leaves free on the disk of the temporary folder.
const freeReserve int64 = 512 << 20

// Downloader fetches files (archives or any other file) from public addresses (mode C) into a cache folder,
// resuming an interrupted transfer with an HTTP Range request.
type Downloader struct {
	client    *http.Client
	dir       string
	maxBytes  int64
	allowHTTP bool
	free      func(dir string) (int64, error)
	stall     time.Duration
}

// downloadMeta is stored next to a download, to resume it and to find it again.
type downloadMeta struct {
	URL          string `json:"url"`
	Name         string `json:"name"`
	Size         int64  `json:"size"` // -1 when the server did not say
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	Complete     bool   `json:"complete"`
}

// Download is a finished download.
type Download struct {
	Path string
	// Name is the file name the server or the address gave.
	Name string
	Size int64
	// ModTime is the Last-Modified time the server gave, zero when it gave none.
	ModTime time.Time
}

func (m downloadMeta) modTime() time.Time {
	t, err := http.ParseTime(m.LastModified)
	if err != nil {
		return time.Time{}
	}
	return t
}

// isArchiveDownload says whether a download is an archive to read (rather than a file to import as it is): its name
// says so, or it has no extension at all and starts like a zip or a gzip stream.
func isArchiveDownload(d Download) bool {
	if IsArchiveName(d.Name) {
		return true
	}
	if path.Ext(d.Name) != "" {
		return false
	}
	return hasArchiveMagic(d.Path)
}

func cacheKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

// rewriteShareURL turns the page address of a Dropbox share (dl=0) into its direct download (dl=1). Other
// addresses are used as they are.
func rewriteShareURL(u *url.URL) *url.URL {
	h := strings.ToLower(u.Hostname())
	if h == "dropbox.com" || strings.HasSuffix(h, ".dropbox.com") {
		q := u.Query()
		if q.Get("dl") != "1" {
			q.Set("dl", "1")
			c := *u
			c.RawQuery = q.Encode()
			return &c
		}
	}
	return u
}

// Fetch downloads rawURL, or returns the download that is already complete. progress is told how many bytes are
// there and how many are expected (-1 when unknown).
func (d *Downloader) Fetch(ctx context.Context, rawURL string, progress func(done, total int64)) (Download, error) {
	u, err := ValidateURL(rawURL, d.allowHTTP)
	if err != nil {
		return Download{}, err
	}
	u = rewriteShareURL(u)
	dir := filepath.Join(d.dir, cacheKey(u.String()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Download{}, fmt.Errorf("create download folder: %w", err)
	}
	final, part, metaPath := filepath.Join(dir, "data"), filepath.Join(dir, "data.part"), filepath.Join(dir, "meta.json")
	meta := downloadMeta{URL: u.String(), Size: -1}
	if b, err := os.ReadFile(metaPath); err == nil {
		var m downloadMeta
		if json.Unmarshal(b, &m) == nil && m.URL == u.String() {
			meta = m
		}
	}
	if meta.Complete {
		if fi, err := os.Stat(final); err == nil && (meta.Size < 0 || fi.Size() == meta.Size) {
			return Download{Path: final, Name: nameOrDefault(meta.Name), Size: fi.Size(), ModTime: meta.modTime()}, nil
		}
		meta = downloadMeta{URL: u.String(), Size: -1}
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		var restart bool
		meta, restart, lastErr = d.transfer(ctx, u, meta, part, metaPath, progress)
		if lastErr == nil {
			break
		}
		if !restart {
			return Download{}, lastErr
		}
		_ = os.Remove(part)
		meta = downloadMeta{URL: u.String(), Size: -1}
	}
	if lastErr != nil {
		return Download{}, lastErr
	}
	if err := checkNotWebPage(part); err != nil {
		_ = os.Remove(part)
		return Download{}, err
	}
	if err := os.Rename(part, final); err != nil {
		return Download{}, fmt.Errorf("finish the download: %w", err)
	}
	fi, err := os.Stat(final)
	if err != nil {
		return Download{}, err
	}
	meta.Complete, meta.Size = true, fi.Size()
	writeMeta(metaPath, meta)
	return Download{Path: final, Name: nameOrDefault(meta.Name), Size: fi.Size(), ModTime: meta.modTime()}, nil
}

func nameOrDefault(n string) string {
	if n == "" {
		return "download"
	}
	return n
}

func writeMeta(p string, m downloadMeta) {
	if b, err := json.Marshal(m); err == nil {
		_ = os.WriteFile(p, b, 0o600)
	}
}

// hasArchiveMagic reports whether the file starts like a zip, gzip, bzip2 or tar stream.
func hasArchiveMagic(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [512]byte
	n, _ := io.ReadFull(f, b[:])
	return n >= 4 && b[0] == 'P' && b[1] == 'K' || n >= 2 && b[0] == 0x1f && b[1] == 0x8b || n >= 3 && b[0] == 'B' && b[1] == 'Z' && b[2] == 'h' || n >= 262 && string(b[257:262]) == "ustar"
}

// checkNotWebPage refuses a web page (a sign-in page, an error page) that was served in place of a file.
func checkNotWebPage(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := io.ReadFull(f, buf)
	if strings.HasPrefix(http.DetectContentType(buf[:n]), "text/html") {
		return fmt.Errorf("the address returned a web page, not a file (a link that needs a sign-in?): use a direct download link: %w", domain.ErrInvalid)
	}
	return nil
}

// transfer does one request. restart is true when the partial file cannot be continued and the transfer must begin again.
func (d *Downloader) transfer(ctx context.Context, u *url.URL, meta downloadMeta, part, metaPath string, progress func(done, total int64)) (_ downloadMeta, restart bool, _ error) {
	var offset int64
	if fi, err := os.Stat(part); err == nil && meta.Size != 0 {
		offset = fi.Size()
	}
	tctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(tctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return meta, false, err
	}
	req.Header.Set("User-Agent", "e-drive-import")
	req.Header.Set("Accept-Encoding", "identity") // a Range request needs the bytes of the file, not of a compressed stream
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
		switch {
		case meta.ETag != "":
			req.Header.Set("If-Range", meta.ETag)
		case meta.LastModified != "":
			req.Header.Set("If-Range", meta.LastModified)
		}
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return meta, false, fmt.Errorf("download: %w", cleanURLError(err))
	}
	defer resp.Body.Close()

	var total int64 = -1
	switch resp.StatusCode {
	case http.StatusOK:
		offset = 0 // the whole file again (no Range support, or the file changed)
		total = resp.ContentLength
	case http.StatusPartialContent:
		start, size, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != offset {
			return meta, true, errors.New("the server answered a different range than the one requested")
		}
		total = size
	case http.StatusRequestedRangeNotSatisfiable:
		return meta, true, errors.New("the partial download no longer matches the file")
	default:
		return meta, false, fmt.Errorf("download: the server answered %s", resp.Status)
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); strings.HasPrefix(ct, "text/html") {
		return meta, false, fmt.Errorf("the address returned a web page, not a file: use a direct download link: %w", domain.ErrInvalid)
	}
	if total > d.maxBytes {
		return meta, false, fmt.Errorf("the file is %d bytes, over the limit of %d: %w", total, d.maxBytes, domain.ErrInvalid)
	}
	if total >= 0 {
		if free, err := d.free(filepath.Dir(part)); err == nil && total-offset+freeReserve > free {
			return meta, false, fmt.Errorf("not enough free space to download %d bytes (%d free): %w", total-offset, free, domain.ErrConflict)
		}
	}
	meta.Size, meta.ETag, meta.LastModified = total, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")
	if meta.Name == "" {
		meta.Name = downloadName(resp, u)
	}
	writeMeta(metaPath, meta)

	flags := os.O_CREATE | os.O_WRONLY
	if offset == 0 {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_APPEND
	}
	f, err := os.OpenFile(part, flags, 0o600)
	if err != nil {
		return meta, false, fmt.Errorf("create the download file: %w", err)
	}
	var stalled atomic.Bool
	timer := time.AfterFunc(d.stall, func() { stalled.Store(true); cancel() })
	defer timer.Stop()
	buf := make([]byte, 128<<10)
	done := offset
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			timer.Reset(d.stall)
			done += int64(n)
			if done > d.maxBytes {
				f.Close()
				_ = os.Remove(part)
				return meta, false, fmt.Errorf("the download is over the limit of %d bytes: %w", d.maxBytes, domain.ErrInvalid)
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return meta, false, fmt.Errorf("write the download: %w", werr)
			}
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if stalled.Load() {
				return meta, false, errors.New("the download stalled: nothing was received for a while")
			}
			if ctx.Err() != nil {
				return meta, false, ctx.Err()
			}
			return meta, false, fmt.Errorf("download: %w", cleanURLError(rerr))
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return meta, false, err
	}
	if err := f.Close(); err != nil {
		return meta, false, err
	}
	if total >= 0 && done != total {
		return meta, false, fmt.Errorf("the download ended after %d of %d bytes", done, total)
	}
	return meta, false, nil
}

// cleanURLError drops the URL from an error of net/http: a share link may carry a secret.
func cleanURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func parseContentRange(h string) (start, total int64, ok bool) {
	// "bytes 100-999/1000"
	rest, found := strings.CutPrefix(strings.TrimSpace(h), "bytes ")
	if !found {
		return 0, 0, false
	}
	rng, size, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, false
	}
	a, _, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, false
	}
	s, err := strconv.ParseInt(a, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	t := int64(-1)
	if size != "*" {
		if t, err = strconv.ParseInt(size, 10, 64); err != nil {
			return 0, 0, false
		}
	}
	return s, t, true
}

// downloadName is the name of the file: the one of Content-Disposition, else the last element of the path.
func downloadName(resp *http.Response, u *url.URL) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil && params["filename"] != "" {
			return SanitizeName(path.Base(strings.ReplaceAll(params["filename"], `\`, "/")))
		}
	}
	if resp.Request != nil && resp.Request.URL != nil {
		u = resp.Request.URL
	}
	if b := path.Base(u.Path); b != "" && b != "." && b != "/" {
		return SanitizeName(b)
	}
	return "download"
}
