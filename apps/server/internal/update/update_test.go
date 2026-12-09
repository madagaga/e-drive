package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestParseSemver(t *testing.T) {
	for _, ok := range []string{"1.2.3", "v0.0.1", "10.20.30", " 1.0.0 "} {
		if _, err := ParseSemver(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "dev", "1.2", "1.2.3.4", "1.2.3-rc1", "1.2.x", "-1.2.3", "1..3", "+1.2.3"} {
		if _, err := ParseSemver(bad); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%q accepted (%v)", bad, err)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0}, {"1.2.4", "1.2.3", 1}, {"1.10.0", "1.9.9", 1}, {"0.9.0", "1.0.0", -1}, {"2.0.0", "1.99.99", 1},
	}
	for _, c := range cases {
		a, _ := ParseSemver(c.a)
		b, _ := ParseSemver(c.b)
		if got := a.Compare(b); got != c.want {
			t.Errorf("%s vs %s = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParseRelease(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	good := fmt.Sprintf(`{"version":"1.2.3","binary":{"linux-arm64":{"sha256":"%s"}},"min_image":"1.2.0","min_app":"1.1.0","api":3}`, strings.ToUpper(sum))
	r, err := ParseRelease([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "1.2.3" || r.MinImage != "1.2.0" || r.MinApp != "1.1.0" || r.API != 3 || r.Binary["linux-arm64"].SHA256 != sum {
		t.Fatalf("parsed %+v", r)
	}
	r, err = ParseRelease([]byte(`{"version":"1.0.0"}`))
	if err != nil || r.MinImage != "0.0.0" || r.MinApp != "0.0.0" {
		t.Fatalf("defaults: %+v %v", r, err)
	}
	for _, bad := range []string{
		`not json`, `{"version":"x"}`, `{"version":"1.0.0","min_image":"abc"}`,
		`{"version":"1.0.0","binary":{"linux-arm64":{"sha256":"zz"}}}`,
		`{"version":"1.0.0","binary":{"linux-arm64":{"sha256":"abcd"}}}`,
	} {
		if _, err := ParseRelease([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// fixture is a fake GitHub serving one release over TLS.
type fixture struct {
	srv      *httptest.Server
	tag      string
	relJSON  Release
	binary   []byte
	prerel   bool
	hits     atomic.Int32
	badSum   bool
	noAssets bool
}

func newFixture(t *testing.T, version string) *fixture {
	t.Helper()
	f := &fixture{tag: "v" + version, binary: []byte("#!fake edrive " + version)}
	sum := sha256.Sum256(f.binary)
	f.relJSON = Release{
		Version: version, MinImage: "1.0.0", MinApp: "1.1.0", API: 3,
		Binary: map[string]BinaryRelease{
			"linux-arm64": {SHA256: hex.EncodeToString(sum[:])}, "linux-amd64": {SHA256: hex.EncodeToString(sum[:])},
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/madagaga/e-drive/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		assets := []map[string]any{}
		if !f.noAssets {
			for _, n := range []string{"release.json", "edrive-linux-arm64", "edrive-linux-amd64"} {
				assets = append(assets, map[string]any{"name": n, "browser_download_url": f.srv.URL + "/dl/" + n})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": f.tag, "prerelease": f.prerel, "assets": assets})
	})
	mux.HandleFunc("/dl/release.json", func(w http.ResponseWriter, r *http.Request) {
		rel := f.relJSON
		if f.badSum {
			rel.Binary = map[string]BinaryRelease{"linux-arm64": {SHA256: strings.Repeat("0", 64)}, "linux-amd64": {SHA256: strings.Repeat("0", 64)}}
		}
		_ = json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/dl/edrive-linux-arm64", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(f.binary) })
	mux.HandleFunc("/dl/edrive-linux-amd64", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(f.binary) })
	f.srv = httptest.NewTLSServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fixture) service(t *testing.T, mod func(*Config)) (*Service, *atomic.Int32) {
	t.Helper()
	var shutdowns atomic.Int32
	cfg := Config{
		Version: "1.0.0", ImageVersion: "1.0.0", StateDir: t.TempDir(), BaseURL: f.srv.URL, Client: f.srv.Client(),
		GOOS: "linux", GOARCH: "arm64", Shutdown: func() { shutdowns.Add(1) },
		RunVersion: func(_ context.Context, path string) (string, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			return strings.TrimPrefix(string(data), "#!fake edrive "), nil
		},
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil)),
	}
	if mod != nil {
		mod(&cfg)
	}
	return New(cfg), &shutdowns
}

func TestCheckAndStatus(t *testing.T) {
	f := newFixture(t, "1.2.0")
	s, _ := f.service(t, nil)
	if st := s.Status(); st.CheckedAt != nil || st.Binary.Available {
		t.Fatalf("before any check: %+v", st)
	}
	if err := s.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if !st.Binary.Available || !st.Binary.CanUpdate || st.Binary.Latest != "1.2.0" || st.Binary.Reason != "" {
		t.Fatalf("binary: %+v", st.Binary)
	}
	if st.Image.Required || st.Image.LatestMin != "1.0.0" || st.App.MinApp != "1.1.0" || st.CheckedAt == nil || st.Error != "" {
		t.Fatalf("status: %+v", st)
	}
	if al := s.Alerts(); len(al) != 1 || al[0].ID != "update.binary" {
		t.Fatalf("alerts: %+v", al)
	}
	// The result survives a restart.
	s2, _ := f.service(t, func(c *Config) { c.StateDir = s.cfg.StateDir })
	if st := s2.Status(); st.Binary.Latest != "1.2.0" {
		t.Fatalf("not stored: %+v", st)
	}
}

func TestCheckUpToDateAndDevBuild(t *testing.T) {
	f := newFixture(t, "1.0.0")
	s, _ := f.service(t, nil)
	if err := s.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Binary.Available || st.Binary.Reason != "" {
		t.Fatalf("up to date: %+v", st.Binary)
	}
	f = newFixture(t, "1.2.0")
	s, _ = f.service(t, func(c *Config) { c.Version = "dev" })
	if err := s.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Binary.Available || st.Binary.Reason != ReasonDevBuild {
		t.Fatalf("dev: %+v", st.Binary)
	}
}

func TestCheckRefusals(t *testing.T) {
	f := newFixture(t, "1.2.0")
	f.prerel = true
	s, _ := f.service(t, nil)
	if err := s.Check(context.Background()); err == nil {
		t.Fatal("pre-release accepted")
	}
	if st := s.Status(); st.Error == "" || st.CheckedAt == nil {
		t.Fatalf("error not reported: %+v", st)
	}
	f.prerel, f.tag = false, "v1.2.0-rc1"
	if err := s.Check(context.Background()); err == nil {
		t.Fatal("rc tag accepted")
	}
	f.tag, f.noAssets = "v1.2.0", true
	if err := s.Check(context.Background()); err == nil {
		t.Fatal("release without release.json accepted")
	}
	f.noAssets, f.tag = false, "v1.3.0" // release.json says 1.2.0
	if err := s.Check(context.Background()); err == nil {
		t.Fatal("tag and release.json mismatch accepted")
	}
}

func TestCheckWithoutAnyRelease(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler()) // GitHub answers 404 when nothing is published
	defer srv.Close()
	s := New(Config{Version: "1.0.0", StateDir: t.TempDir(), BaseURL: srv.URL, Client: srv.Client(), Log: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	if err := s.Check(context.Background()); err != nil {
		t.Fatalf("no release is not an error: %v", err)
	}
	if st := s.Status(); st.Error != "" || st.CheckedAt == nil || st.Binary.Available {
		t.Fatalf("status: %+v", st)
	}
}

func TestCheckRejectsPlainHTTP(t *testing.T) {
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	s := New(Config{Version: "1.0.0", StateDir: t.TempDir(), BaseURL: plain.URL, Log: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	if err := s.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("http base accepted: %v", err)
	}
}

func TestEnabledFollowsSetting(t *testing.T) {
	f := newFixture(t, "1.2.0")
	var on atomic.Bool
	s, _ := f.service(t, func(c *Config) { c.Enabled = on.Load })
	if s.Status().Enabled {
		t.Fatal("reported enabled")
	}
	on.Store(true)
	if !s.Status().Enabled {
		t.Fatal("reported disabled")
	}
}

func TestUpdateBinary(t *testing.T) {
	f := newFixture(t, "1.2.0")
	s, shutdowns := f.service(t, nil)
	v, err := s.UpdateBinary(context.Background())
	if err != nil || v != "1.2.0" {
		t.Fatalf("update: %q %v", v, err)
	}
	bin := filepath.Join(s.cfg.StateDir, "bin")
	got, err := os.ReadFile(filepath.Join(bin, "edrive"))
	if err != nil || string(got) != string(f.binary) {
		t.Fatalf("binary: %q %v", got, err)
	}
	if fi, _ := os.Stat(filepath.Join(bin, "edrive")); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("not executable: %v", fi.Mode())
	}
	if ver, _ := os.ReadFile(filepath.Join(bin, "edrive.version")); strings.TrimSpace(string(ver)) != "1.2.0" {
		t.Errorf("version file %q", ver)
	}
	if _, err := os.Stat(filepath.Join(bin, "edrive.new")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("edrive.new left behind: %v", err)
	}
	if shutdowns.Load() != 0 {
		t.Fatal("UpdateBinary must not restart by itself")
	}
	s.Restart()
	deadline := time.Now().Add(3 * time.Second)
	for shutdowns.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if shutdowns.Load() != 1 {
		t.Fatal("no shutdown after Restart")
	}
	if !s.Status().Binary.Installed {
		t.Error("not reported as installed")
	}
}

func TestUpdateBinaryClearsFailureState(t *testing.T) {
	f := newFixture(t, "1.2.0")
	s, _ := f.service(t, nil)
	bin := filepath.Join(s.cfg.StateDir, "bin")
	_ = os.MkdirAll(bin, 0o750)
	_ = os.WriteFile(filepath.Join(bin, "failures"), []byte("3"), 0o644)
	_ = os.WriteFile(filepath.Join(bin, "reverted"), []byte("1.1.0"), 0o644)
	if _, err := s.UpdateBinary(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"failures", "reverted"} {
		if _, err := os.Stat(filepath.Join(bin, n)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still present", n)
		}
	}
}

func TestUpdateBinaryRefusals(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(*fixture)
		mod    func(*Config)
		reason string
	}{
		{name: "sha mismatch", setup: func(f *fixture) { f.badSum = true }, reason: "sha256 mismatch"},
		{name: "min image", setup: func(f *fixture) { f.relJSON.MinImage = "1.1.0" }, reason: ReasonImageRequired},
		{name: "not in image", mod: func(c *Config) { c.ImageVersion = "" }, reason: ReasonNotInImage},
		{name: "unsupported arch", mod: func(c *Config) { c.GOARCH = "arm" }, reason: ReasonPlatform},
		{name: "windows", mod: func(c *Config) { c.GOOS = "windows" }, reason: ReasonPlatform},
		{name: "up to date", mod: func(c *Config) { c.Version = "1.2.0" }, reason: "already up to date"},
		{name: "dev build", mod: func(c *Config) { c.Version = "dev" }, reason: ReasonDevBuild},
		{name: "wrong version reported", mod: func(c *Config) {
			c.RunVersion = func(context.Context, string) (string, error) { return "9.9.9", nil }
		}, reason: "reports version"},
		{name: "binary does not run", mod: func(c *Config) {
			c.RunVersion = func(context.Context, string) (string, error) { return "", errors.New("exec format error") }
		}, reason: "exec format error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, "1.2.0")
			if c.setup != nil {
				c.setup(f)
			}
			s, shutdowns := f.service(t, c.mod)
			_, err := s.UpdateBinary(context.Background())
			if err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Fatalf("err = %v, want %q", err, c.reason)
			}
			bin := filepath.Join(s.cfg.StateDir, "bin")
			for _, n := range []string{"edrive", "edrive.new", "edrive.version"} {
				if _, err := os.Stat(filepath.Join(bin, n)); err == nil {
					t.Errorf("%s exists after a refused update", n)
				}
			}
			if shutdowns.Load() != 0 {
				t.Error("restarted")
			}
		})
	}
}

func TestUpdateBinaryConflictErrors(t *testing.T) {
	f := newFixture(t, "1.2.0")
	s, _ := f.service(t, func(c *Config) { c.ImageVersion = "" })
	if _, err := s.UpdateBinary(context.Background()); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("not a conflict: %v", err)
	}
}

func TestRevert(t *testing.T) {
	f := newFixture(t, "1.2.0")
	s, _ := f.service(t, nil)
	if err := s.Revert(); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("revert with nothing installed: %v", err)
	}
	if _, err := s.UpdateBinary(context.Background()); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(s.cfg.StateDir, "bin")
	_ = os.WriteFile(filepath.Join(bin, "failures"), []byte("2"), 0o644)
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(bin)
	if len(left) != 0 {
		t.Fatalf("left in bin: %v", left)
	}
	if st := s.Status(); st.Binary.Installed {
		t.Fatal("still installed")
	}
}

func TestRevertedMarkerIsReported(t *testing.T) {
	f := newFixture(t, "1.2.0")
	s, _ := f.service(t, nil)
	bin := filepath.Join(s.cfg.StateDir, "bin")
	_ = os.MkdirAll(bin, 0o750)
	_ = os.WriteFile(filepath.Join(bin, "reverted"), []byte("1.1.0"), 0o644)
	if !s.Status().Binary.Reverted {
		t.Fatal("not reported")
	}
	if al := s.Alerts(); len(al) == 0 || al[0].ID != "update.reverted" {
		t.Fatalf("alerts: %+v", al)
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
}

func TestHealthyResetsFailures(t *testing.T) {
	f := newFixture(t, "1.0.0")
	s, _ := f.service(t, func(c *Config) { c.Override = true; c.HealthyAfter = 20 * time.Millisecond })
	bin := filepath.Join(s.cfg.StateDir, "bin")
	_ = os.MkdirAll(bin, 0o750)
	_ = os.WriteFile(filepath.Join(bin, "failures"), []byte("2"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(bin, "failures")); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("failures counter not reset")
}
