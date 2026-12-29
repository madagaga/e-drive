// Package mobileapp serves the Android application that the image ships next to the server: the APK and a small
// metadata file (app.json) written when it was built.
package mobileapp

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"e-drive/internal/domain"
	"e-drive/internal/update"
)

const (
	apkName  = "e-drive.apk"
	metaName = "app.json"
	// maxMeta bounds the metadata file, which holds four short values.
	maxMeta = 4 << 10
)

// minVersion is the single source of truth of the oldest app version this server still serves; the release
// workflow reads the same file.
//
//go:embed min-app-version
var minVersion string

// MinVersion returns the oldest app version the running server still serves.
func MinVersion() string { return strings.TrimSpace(minVersion) }

var (
	versionRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
	sha256Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Store is the application found in a directory when the server started.
type Store struct {
	path string
	pkg  domain.AppPackage
	ok   bool
}

// Load reads and checks the application of dir. A missing or bad file is never an error: the server then has no
// application to offer, which is logged once. The APK is not hashed (tens of megabytes at every start would be slow
// on a small machine); its size must match the metadata. An empty dir means no application.
func Load(dir string, log *slog.Logger) *Store {
	s := &Store{}
	if dir == "" {
		return s
	}
	path := filepath.Join(dir, apkName)
	pkg, err := read(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		log.Info("no Android app to serve", "dir", dir)
		return s
	case err != nil:
		log.Warn("the Android app is not served", "dir", dir, "err", err)
		return s
	}
	s.path, s.pkg, s.ok = path, pkg, true
	v, _ := update.ParseSemver(pkg.Version)
	if min, err := update.ParseSemver(MinVersion()); err == nil && v.Compare(min) < 0 {
		log.Warn("the Android app of the image is older than this server serves: update the image", "version", pkg.Version, "min_app", MinVersion())
	} else {
		log.Info("Android app available", "version", pkg.Version)
	}
	return s
}

func read(dir string) (domain.AppPackage, error) {
	var pkg domain.AppPackage
	f, err := os.Open(filepath.Join(dir, metaName))
	if err != nil {
		return pkg, err
	}
	defer f.Close()
	var m struct {
		Version     string `json:"version"`
		VersionCode int    `json:"version_code"`
		Size        int64  `json:"size"`
		SHA256      string `json:"sha256"`
	}
	if err := json.NewDecoder(io.LimitReader(f, maxMeta)).Decode(&m); err != nil {
		return pkg, fmt.Errorf("%s: %w", metaName, err)
	}
	switch {
	case !versionRe.MatchString(m.Version):
		return pkg, fmt.Errorf("%s: version %q is not X.Y.Z", metaName, m.Version)
	case m.VersionCode <= 0:
		return pkg, fmt.Errorf("%s: version_code must be positive", metaName)
	case m.Size <= 0:
		return pkg, fmt.Errorf("%s: size must be positive", metaName)
	case !sha256Re.MatchString(m.SHA256):
		return pkg, fmt.Errorf("%s: sha256 is not 64 lowercase hexadecimal characters", metaName)
	}
	st, err := os.Stat(filepath.Join(dir, apkName))
	if err != nil {
		// Metadata without its file is a broken image, not a build without the app: keep it out of fs.ErrNotExist.
		return pkg, fmt.Errorf("%s: %v", apkName, err)
	}
	if !st.Mode().IsRegular() || st.Size() != m.Size {
		return pkg, fmt.Errorf("%s: %d bytes, %s says %d", apkName, st.Size(), metaName, m.Size)
	}
	return domain.AppPackage{Version: m.Version, VersionCode: m.VersionCode, Size: m.Size, SHA256: m.SHA256}, nil
}

// MinVersion returns the oldest app version the running server still serves.
func (s *Store) MinVersion() string { return MinVersion() }

// Package returns the application on offer, if any.
func (s *Store) Package() (domain.AppPackage, bool) { return s.pkg, s.ok }

// Open opens the APK for streaming; the caller closes it. domain.ErrNotFound when there is none, or when the file
// no longer is the one that was checked at start.
func (s *Store) Open() (io.ReadSeekCloser, domain.AppPackage, error) {
	if !s.ok {
		return nil, domain.AppPackage{}, fmt.Errorf("Android app: %w", domain.ErrNotFound)
	}
	f, err := os.Open(s.path)
	if err != nil {
		return nil, domain.AppPackage{}, fmt.Errorf("Android app: %v: %w", err, domain.ErrNotFound)
	}
	if st, err := f.Stat(); err != nil || st.Size() != s.pkg.Size {
		f.Close()
		return nil, domain.AppPackage{}, fmt.Errorf("Android app: the file changed: %w", domain.ErrNotFound)
	}
	return f, s.pkg, nil
}
