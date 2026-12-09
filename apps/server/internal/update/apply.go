package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// notAllowed builds an error matching domain.ErrConflict: the change cannot be done now.
func notAllowed(reason string) error {
	return fmt.Errorf("%s: %w", reason, domain.ErrConflict)
}

// runVersion runs "<path> version" and returns the trimmed output.
func runVersion(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// UpdateBinary downloads the latest binary into <state>/bin, verifies it and puts it in place. The new binary runs
// from the next start: the caller answers its request then calls Restart. It returns the installed version.
func (s *Service) UpdateBinary(ctx context.Context) (string, error) {
	if !s.applyMu.TryLock() {
		return "", notAllowed("another binary change is in progress")
	}
	defer s.applyMu.Unlock()
	if err := s.Check(ctx); err != nil {
		return "", fmt.Errorf("check for updates: %w", err)
	}
	st := s.Status()
	if !st.Binary.Available {
		if st.Binary.Reason != "" {
			return "", notAllowed(st.Binary.Reason)
		}
		return "", notAllowed("already up to date")
	}
	if !st.Binary.CanUpdate {
		return "", notAllowed(st.Binary.Reason)
	}
	s.mu.RLock()
	latest := s.state.Latest
	s.mu.RUnlock()
	platform := s.platform()
	want := latest.Release.Binary[platform].SHA256
	version := latest.Release.Version

	if err := os.MkdirAll(s.binDir(), 0o750); err != nil {
		return "", fmt.Errorf("create bin dir: %w", err)
	}
	newPath := filepath.Join(s.binDir(), "edrive.new")
	defer os.Remove(newPath) // nothing is left behind on failure; after the rename it is already gone

	dctx, cancel := context.WithTimeout(ctx, downloadTime)
	defer cancel()
	if err := s.download(dctx, latest.Assets["edrive-"+platform], newPath, want); err != nil {
		return "", err
	}
	got, err := s.cfg.RunVersion(ctx, newPath)
	if err != nil {
		return "", fmt.Errorf("run the new binary: %w", err)
	}
	if got != version {
		return "", fmt.Errorf("the new binary reports version %q, expected %q: %w", got, version, domain.ErrInvalid)
	}
	// A new binary gets a fresh start: forget the failures of the previous one.
	_ = os.Remove(filepath.Join(s.binDir(), "failures"))
	_ = os.Remove(filepath.Join(s.binDir(), "reverted"))
	if err := os.Rename(newPath, filepath.Join(s.binDir(), "edrive")); err != nil {
		return "", fmt.Errorf("install the new binary: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(s.binDir(), "edrive.version"), []byte(version+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("write the version file: %w", err)
	}
	s.cfg.Log.Info("binary update installed", "from", s.cfg.Version, "to", version)
	return version, nil
}

// download fetches raw into dest (mode 0755) and checks its sha256 against want.
func (s *Service) download(ctx context.Context, raw, dest, want string) error {
	if raw == "" {
		return errors.New("the release has no binary for this platform")
	}
	if err := requireHTTPS(raw); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "e-drive")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("download the binary: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download the binary: %s", resp.Status)
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxBinary+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download the binary: %w", err)
	}
	if n > maxBinary {
		return fmt.Errorf("the binary is larger than %d bytes: %w", maxBinary, domain.ErrInvalid)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("sha256 mismatch for the downloaded binary: %w", domain.ErrInvalid)
	}
	return os.Chmod(dest, 0o755)
}

// Revert removes the updated binary (and its bookkeeping) so that the next start runs the one of the image.
// The caller answers its request then calls Restart.
func (s *Service) Revert() error {
	if !s.applyMu.TryLock() {
		return notAllowed("another binary change is in progress")
	}
	defer s.applyMu.Unlock()
	st := s.Status()
	if !st.Binary.Installed && !st.Binary.Reverted {
		return notAllowed("no updated binary is installed")
	}
	matches, _ := filepath.Glob(filepath.Join(s.binDir(), "edrive*"))
	matches = append(matches, filepath.Join(s.binDir(), "failures"), filepath.Join(s.binDir(), "reverted"))
	for _, m := range matches {
		if err := os.Remove(m); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", filepath.Base(m), err)
		}
	}
	s.cfg.Log.Info("updated binary removed, the image binary runs at the next start")
	return nil
}

// Restart stops the server shortly after the caller has answered its request; the container restarts it.
func (s *Service) Restart() {
	if s.cfg.Shutdown == nil {
		s.cfg.Log.Warn("no shutdown function: restart the server by hand")
		return
	}
	go func() {
		time.Sleep(restartDelay)
		s.cfg.Shutdown()
	}()
}
