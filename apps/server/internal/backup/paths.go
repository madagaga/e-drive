package backup

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"e-drive/internal/domain"
)

// SnapshotLayout is the time layout of a snapshot name (local time): 2026-12-08T030000.
const SnapshotLayout = "2006-01-02T150405"

const partialSuffix = ".partial"

var (
	snapshotRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{6}$`)
	// idRe matches space ids and the instance directory component.
	idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	// remotePathRe is the whole set of characters allowed in a path on the remote machine. It has no space, quote,
	// backslash, dollar, backtick, semicolon, pipe, ampersand, glob character or newline, so a path is inert when
	// the remote shell reads it (it is quoted anyway).
	remotePathRe = regexp.MustCompile(`^/[A-Za-z0-9._@%+=,:/-]*$`)
	hostRe       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)
	userRe       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}$`)
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, a...), domain.ErrInvalid)
}

// SnapshotName returns the name of the snapshot taken at t.
func SnapshotName(t time.Time) string { return t.Format(SnapshotLayout) }

// IsSnapshotName reports whether s is the name of a complete snapshot.
func IsSnapshotName(s string) bool { return snapshotRe.MatchString(s) }

// ParseSnapshotName returns the time of a snapshot name (local time).
func ParseSnapshotName(s string) (time.Time, bool) {
	if !IsSnapshotName(s) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(SnapshotLayout, s, time.Local)
	return t, err == nil
}

// ValidateID checks a space id used as a path component.
func ValidateID(id string) error {
	if !idRe.MatchString(id) {
		return invalid("invalid id %q", id)
	}
	return nil
}

// ValidateLocalPath checks the destination directory of a local backup: absolute, clean, no ".." and no control
// character. It returns the cleaned path.
func ValidateLocalPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", invalid("the destination path is empty")
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return "", invalid("the destination path contains a control character")
	}
	if !filepath.IsAbs(p) {
		return "", invalid("the destination path must be absolute")
	}
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		if part == ".." {
			return "", invalid("the destination path must not contain \"..\"")
		}
	}
	c := filepath.Clean(p)
	if c == filepath.Dir(c) { // a filesystem root
		return "", invalid("choose a folder, not the root of a disk")
	}
	return c, nil
}

// ValidateRemotePath checks the directory on the remote machine: absolute, only the characters of remotePathRe,
// no ".." and not the root. It returns the cleaned path.
func ValidateRemotePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if !remotePathRe.MatchString(p) {
		return "", invalid("the remote path must be absolute and use only letters, digits and . _ - @ %% + = , : /")
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return "", invalid("the remote path must not contain \"..\"")
		}
	}
	c := path.Clean(p)
	if c == "/" {
		return "", invalid("choose a folder, not the root of the remote disk")
	}
	return c, nil
}

// ValidateHost checks the host name or IPv4 address of an SSH destination.
func ValidateHost(h string) error {
	if !hostRe.MatchString(h) {
		return invalid("invalid host name %q", h)
	}
	return nil
}

// ValidateUser checks the user name of an SSH destination.
func ValidateUser(u string) error {
	if !userRe.MatchString(u) {
		return invalid("invalid user name %q", u)
	}
	return nil
}

// cleanRel validates a path inside a snapshot (slash-separated, relative) typed by the owner and returns its
// cleaned form, "" for the root. Names may hold any character except NUL and control characters.
func cleanRel(p string) (string, error) {
	p = strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
	if p == "" {
		return "", nil
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return "", invalid("the path contains a control character")
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." || part == "." || part == "" {
			return "", invalid("invalid path")
		}
	}
	return p, nil
}

// shQuote quotes s for a POSIX shell.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// instanceDir is the directory of this instance under the destination.
func instanceDir(instanceID string) string {
	id := strings.ReplaceAll(strings.ToLower(instanceID), "-", "")
	if len(id) > 12 {
		id = id[:12]
	}
	if id == "" {
		id = "instance"
	}
	return "edrive-" + id
}
