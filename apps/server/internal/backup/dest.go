package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Entry is a file or folder of a destination.
type Entry struct {
	Name    string
	Dir     bool
	Size    int64
	ModTime time.Time
}

// destination is the place the snapshots are written to: a directory of this machine, or a directory of a remote
// one reached over SSH. Every path it takes is relative to the directory of this instance and was validated.
type destination interface {
	// ListDir lists a directory (non-recursive); a missing directory is an empty one.
	ListDir(ctx context.Context, rel string) ([]Entry, error)
	Rename(ctx context.Context, from, to string) error
	// RemoveSnapshot deletes the directory snapshots/<name> or snapshots/<name>.partial.
	RemoveSnapshot(ctx context.Context, name string) error
	// ReadFile returns a small file, "" when it does not exist.
	ReadFile(ctx context.Context, rel string) (string, error)
	WriteFile(ctx context.Context, rel, content string) error
	// Target is the rsync end for rel; Abs the absolute path as the receiving side sees it (for --link-dest).
	Target(rel string) string
	Abs(rel string) string
	// RSH is the value of rsync -e ("" for a local destination).
	RSH() string
	// Check makes sure that the destination exists and can be written to.
	Check(ctx context.Context) error
}

var snapshotDirRe = regexp.MustCompile(`^snapshots/\d{4}-\d{2}-\d{2}T\d{6}(\.partial)?$`)

// ---- Local ------------------------------------------------------------------------------------

type localDest struct{ root string }

func (d localDest) join(rel string) (string, error) {
	rel, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	return filepath.Join(d.root, filepath.FromSlash(rel)), nil
}

// resolve joins rel to the root and refuses a path that leaves the root through a symbolic link (the snapshot of a
// space may hold links to anywhere).
func (d localDest) resolve(rel string) (string, error) {
	p, err := d.join(rel)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(d.root)
	if err != nil {
		return "", err
	}
	if r, err := filepath.Rel(root, real); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", invalid("the path leaves the backup")
	}
	return real, nil
}

func (d localDest) ListDir(_ context.Context, rel string) ([]Entry, error) {
	p, err := d.resolve(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(p)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", rel, err)
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		fi, err := os.Lstat(filepath.Join(p, de.Name()))
		if err != nil || fi.Mode()&fs.ModeSymlink != 0 || !fi.IsDir() && !fi.Mode().IsRegular() {
			continue // links and special files are not offered
		}
		out = append(out, Entry{Name: de.Name(), Dir: fi.IsDir(), Size: fi.Size(), ModTime: fi.ModTime()})
	}
	return out, nil
}

func (d localDest) Rename(_ context.Context, from, to string) error {
	a, err := d.join(from)
	if err != nil {
		return err
	}
	b, err := d.join(to)
	if err != nil {
		return err
	}
	if err := os.Rename(a, b); err != nil {
		return fmt.Errorf("rename %s: %w", from, err)
	}
	return nil
}

func (d localDest) RemoveSnapshot(_ context.Context, name string) error {
	rel := "snapshots/" + name
	if !snapshotDirRe.MatchString(rel) {
		return invalid("not a snapshot: %q", name)
	}
	p, err := d.join(rel)
	if err != nil {
		return err
	}
	return os.RemoveAll(p)
}

func (d localDest) ReadFile(_ context.Context, rel string) (string, error) {
	p, err := d.join(rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(b)), err
}

func (d localDest) WriteFile(_ context.Context, rel, content string) error {
	p, err := d.join(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (d localDest) Target(rel string) string {
	p, _ := d.join(rel)
	return filepath.ToSlash(p)
}
func (d localDest) Abs(rel string) string { return d.Target(rel) }
func (d localDest) RSH() string           { return "" }

func (d localDest) Check(_ context.Context) error {
	if err := os.MkdirAll(d.root, 0o755); err != nil {
		return fmt.Errorf("create the destination folder: %w", err)
	}
	probe := filepath.Join(d.root, ".edrive-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return fmt.Errorf("the destination folder is not writable: %w", err)
	}
	return os.Remove(probe)
}

// ---- SSH --------------------------------------------------------------------------------------

type sshDest struct {
	cfg        Config
	root       string // directory of the instance on the remote machine
	keyFile    string
	knownHosts string
	run        Runner
	tmpDir     string
}

func (d sshDest) remote(rel string) (string, error) {
	rel, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	p := path.Join(d.root, rel)
	if !remotePathRe.MatchString(p) {
		return "", invalid("unsupported character in the path %q", rel)
	}
	return p, nil
}

func (d sshDest) ssh(ctx context.Context, command string) (string, error) {
	name, args := sshCommand(d.cfg, d.keyFile, d.knownHosts, command)
	var out strings.Builder
	errText, err := d.run.Run(ctx, name, args, func(l string) { out.WriteString(l + "\n") })
	if err != nil {
		return out.String(), fmt.Errorf("ssh %s@%s: %w: %s", d.cfg.User, d.cfg.Host, err, errText)
	}
	return out.String(), nil
}

var listRe = regexp.MustCompile(`^([-dl])\S{9}\s+([\d,]+)\s+(\d{4}/\d{2}/\d{2})\s+(\d{2}:\d{2}:\d{2})\s(.*)$`)

func (d sshDest) ListDir(ctx context.Context, rel string) ([]Entry, error) {
	// The path may name anything inside a snapshot; -s keeps the remote shell out of it.
	if _, err := cleanRel(rel); err != nil {
		return nil, err
	}
	args := []string{"-d", "--list-only", "--no-human-readable", "-s", "-e", d.RSH(), "--", d.Target(rel) + "/"}
	var entries []Entry
	errText, err := d.run.Run(ctx, "rsync", args, func(l string) {
		m := listRe.FindStringSubmatch(l)
		if m == nil || m[1] == "l" || m[5] == "." {
			return
		}
		size, _ := strconv.ParseInt(strings.ReplaceAll(m[2], ",", ""), 10, 64)
		at, _ := time.ParseInLocation("2006/01/02 15:04:05", m[3]+" "+m[4], time.Local)
		entries = append(entries, Entry{Name: m[5], Dir: m[1] == "d", Size: size, ModTime: at})
	})
	if err != nil {
		if strings.Contains(errText, "No such file") {
			return nil, nil
		}
		return nil, fmt.Errorf("list %s: %w: %s", rel, err, errText)
	}
	return entries, nil
}

func (d sshDest) Rename(ctx context.Context, from, to string) error {
	a, err := d.remote(from)
	if err != nil {
		return err
	}
	b, err := d.remote(to)
	if err != nil {
		return err
	}
	_, err = d.ssh(ctx, "mv -- "+shQuote(a)+" "+shQuote(b))
	return err
}

func (d sshDest) RemoveSnapshot(ctx context.Context, name string) error {
	rel := "snapshots/" + name
	if !snapshotDirRe.MatchString(rel) {
		return invalid("not a snapshot: %q", name)
	}
	p, err := d.remote(rel)
	if err != nil {
		return err
	}
	_, err = d.ssh(ctx, "rm -rf -- "+shQuote(p))
	return err
}

func (d sshDest) ReadFile(ctx context.Context, rel string) (string, error) {
	p, err := d.remote(rel)
	if err != nil {
		return "", err
	}
	out, err := d.ssh(ctx, "if [ -f "+shQuote(p)+" ]; then cat -- "+shQuote(p)+"; fi")
	return strings.TrimSpace(out), err
}

func (d sshDest) WriteFile(ctx context.Context, rel, content string) error {
	if _, err := d.remote(rel); err != nil {
		return err
	}
	if err := os.MkdirAll(d.tmpDir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(d.tmpDir, "marker-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	job := rsyncJob{src: filepath.ToSlash(f.Name()), dst: d.Target(rel), rsh: d.RSH()}
	if errText, err := d.run.Run(ctx, "rsync", job.args(), nil); err != nil {
		return fmt.Errorf("write %s: %w: %s", rel, err, errText)
	}
	return nil
}

func (d sshDest) Target(rel string) string {
	rel, _ = cleanRel(rel)
	return d.cfg.User + "@" + d.cfg.Host + ":" + path.Join(d.root, rel)
}
func (d sshDest) Abs(rel string) string { rel, _ = cleanRel(rel); return path.Join(d.root, rel) }
func (d sshDest) RSH() string           { return rshString(d.cfg, d.keyFile, d.knownHosts) }

func (d sshDest) Check(ctx context.Context) error {
	if !remotePathRe.MatchString(d.root) {
		return invalid("unsupported character in the remote path")
	}
	out, err := d.ssh(ctx, "mkdir -p -- "+shQuote(d.root)+" && command -v rsync >/dev/null && echo edrive-ok")
	if err != nil {
		return err
	}
	if !strings.Contains(out, "edrive-ok") {
		return &testError{"remote.rsync.missing", errors.New("rsync is not installed on the remote machine")}
	}
	return nil
}
