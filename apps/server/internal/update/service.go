package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"e-drive/internal/domain"
)

// Defaults.
const (
	DefaultBaseURL = "https://api.github.com"
	DefaultRepo    = "madagaga/e-drive"
	// CheckEvery is the period of the background check.
	CheckEvery = 24 * time.Hour
	// HealthyAfter is how long the server of an updated binary must run before the crash counter is reset.
	HealthyAfter = 60 * time.Second

	checkTimeout   = 30 * time.Second
	maxAPIResponse = 1 << 20
	maxBinary      = 256 << 20
	downloadTime   = 15 * time.Minute
	restartDelay   = 500 * time.Millisecond
)

// Reasons why the binary cannot be updated from here.
const (
	ReasonDevBuild      = "development build"
	ReasonNotInImage    = "not running from the e-drive image"
	ReasonPlatform      = "unsupported platform"
	ReasonNotWritable   = "state directory is not writable"
	ReasonImageRequired = "image update required"
	ReasonImageUnknown  = "image version unknown"
	ReasonNoRelease     = "no release information yet"
)

// Config groups the dependencies of Service.
type Config struct {
	// Version is the version of the running binary ("dev" for a local build); ImageVersion the one of the image
	// ("" outside the image).
	Version, ImageVersion string
	StateDir              string
	// Override says that the running binary is the updated one of the state directory, not the one of the image.
	Override bool
	// BaseURL and Repo locate the releases (api.github.com and madagaga/e-drive by default). Only https is used.
	BaseURL, Repo string
	// Client performs the requests (a client with timeouts by default); redirects are limited to https.
	Client *http.Client
	// Enabled says whether the background check is on (the update_check setting); nil means on.
	Enabled func() bool
	// Shutdown stops the server gracefully (exit code 0), so that the container restarts it.
	Shutdown func()
	// GOOS and GOARCH default to the runtime values; tests replace them.
	GOOS, GOARCH string
	// RunVersion runs "<path> version" and returns its output; it is replaced by tests.
	RunVersion func(ctx context.Context, path string) (string, error)
	// CheckEvery and HealthyAfter default to the constants of the same name.
	CheckEvery, HealthyAfter time.Duration
	Log                      *slog.Logger
	Now                      func() time.Time
	// Notify, when set, is told once per release that a newer version is available.
	Notify domain.Notifier
}

// stored is what the last check left; it survives restarts.
type stored struct {
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
	// Latest is the newest release; nil before the first successful check.
	Latest *Latest `json:"latest,omitempty"`
	// Notified is the last version the notification center was told about, so that it is told once per version.
	Notified string `json:"notified,omitempty"`
}

// Latest is the newest release.
type Latest struct {
	Release Release `json:"release"`
	// Assets maps an asset name to its download address.
	Assets map[string]string `json:"assets"`
}

// Service checks for releases and updates the binary. It is safe for concurrent use.
type Service struct {
	cfg    Config
	client *http.Client

	checkMu sync.Mutex // serializes the checks
	applyMu sync.Mutex // one binary change at a time

	mu    sync.RWMutex
	state stored
}

// New builds a Service and reads the last stored result.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.Repo == "" {
		cfg.Repo = DefaultRepo
	}
	if cfg.GOOS == "" {
		cfg.GOOS = runtime.GOOS
	}
	if cfg.GOARCH == "" {
		cfg.GOARCH = runtime.GOARCH
	}
	if cfg.RunVersion == nil {
		cfg.RunVersion = runVersion
	}
	if cfg.CheckEvery <= 0 {
		cfg.CheckEvery = CheckEvery
	}
	if cfg.HealthyAfter <= 0 {
		cfg.HealthyAfter = HealthyAfter
	}
	base := cfg.Client
	if base == nil {
		base = &http.Client{}
	}
	c := *base
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return fmt.Errorf("redirect to %q refused: https only", req.URL.Scheme)
		}
		return nil
	}
	s := &Service{cfg: cfg, client: &c}
	if data, err := os.ReadFile(s.statePath()); err == nil {
		var st stored
		if json.Unmarshal(data, &st) == nil {
			s.state = st
		}
	}
	return s
}

func (s *Service) statePath() string { return filepath.Join(s.cfg.StateDir, "update.json") }
func (s *Service) binDir() string    { return filepath.Join(s.cfg.StateDir, "bin") }

func (s *Service) enabled() bool { return s.cfg.Enabled == nil || s.cfg.Enabled() }

// Run checks once a day while ctx lives (unless the check is turned off) and resets the crash counter of an
// updated binary once it has been healthy for a while. It blocks until ctx is done.
func (s *Service) Run(ctx context.Context) {
	if s.cfg.Override {
		go func() {
			select {
			case <-ctx.Done():
			case <-time.After(s.cfg.HealthyAfter):
				if err := os.Remove(filepath.Join(s.binDir(), "failures")); err != nil && !errors.Is(err, os.ErrNotExist) {
					s.cfg.Log.Warn("cannot reset the start failure counter", "err", err)
				}
			}
		}()
	}
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	first := time.NewTimer(30 * time.Second) // let the server settle before the first request
	defer first.Stop()
	due := func() {
		if !s.enabled() {
			return
		}
		s.mu.RLock()
		last := s.state.CheckedAt
		s.mu.RUnlock()
		if s.cfg.Now().Sub(last) < s.cfg.CheckEvery {
			return
		}
		if err := s.Check(ctx); err != nil {
			s.cfg.Log.Warn("update check failed", "err", err)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
			due()
		case <-tick.C:
			due()
		}
	}
}

func requireHTTPS(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("address %q is not an https address: %w", raw, domain.ErrInvalid)
	}
	return nil
}

func (s *Service) get(ctx context.Context, raw string, accept string, limit int64) ([]byte, error) {
	if err := requireHTTPS(raw); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "e-drive")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("GET %s: %s: %w", req.URL.Host, resp.Status, errNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", req.URL.Host, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response from %s is too large", req.URL.Host)
	}
	return data, nil
}

// Check asks GitHub for the latest release and stores the outcome. It runs on demand even when the background
// check is turned off: pressing the button is the consent.
func (s *Service) Check(ctx context.Context) error {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	latest, err := s.fetchLatest(ctx)
	s.mu.Lock()
	s.state.CheckedAt = s.cfg.Now().UTC()
	if err != nil {
		s.state.Error = err.Error()
	} else {
		s.state.Error, s.state.Latest = "", latest
	}
	snapshot := s.state
	s.mu.Unlock()
	s.persist(snapshot)
	if err == nil {
		s.announce(ctx)
	}
	return err
}

// announce tells the notification center about a newer release, once per version (it survives restarts and
// does not come back after the notification was read).
func (s *Service) announce(ctx context.Context) {
	if s.cfg.Notify == nil {
		return
	}
	st := s.Status()
	if !st.Binary.Available {
		return
	}
	s.mu.Lock()
	if s.state.Notified == st.Binary.Latest {
		s.mu.Unlock()
		return
	}
	s.state.Notified = st.Binary.Latest
	snapshot := s.state
	s.mu.Unlock()
	s.persist(snapshot)
	s.cfg.Notify(ctx, domain.Notification{
		Kind: "update.available", Code: "update.available", Params: map[string]any{"latest": st.Binary.Latest, "current": st.Binary.Current}, Severity: domain.SeverityInfo, Title: "A new version is available",
		Body: fmt.Sprintf("Version %s is available (current %s).", st.Binary.Latest, st.Binary.Current),
		Link: "/settings/system", DedupKey: "update.available",
	})
}

func (s *Service) persist(st stored) {
	data, err := json.Marshal(st)
	if err == nil {
		err = writeFileAtomic(s.statePath(), data, 0o600)
	}
	if err != nil {
		s.cfg.Log.Warn("cannot store the update check result", "err", err)
	}
}

// errNotFound is a 404: for the latest release, it means the repository has no published release yet.
var errNotFound = errors.New("not found")

func (s *Service) fetchLatest(ctx context.Context) (*Latest, error) {
	data, err := s.get(ctx, fmt.Sprintf("%s/repos/%s/releases/latest", trimSlash(s.cfg.BaseURL), s.cfg.Repo),
		"application/vnd.github+json", maxAPIResponse)
	if errors.Is(err, errNotFound) {
		return nil, nil // nothing published yet: not an error
	}
	if err != nil {
		return nil, fmt.Errorf("fetch latest release: %w", err)
	}
	var gh githubRelease
	if err := json.Unmarshal(data, &gh); err != nil {
		return nil, fmt.Errorf("decode latest release: %w", err)
	}
	if gh.Draft || gh.Prerelease {
		return nil, errors.New("the latest release is a draft or a pre-release")
	}
	tag, err := ParseSemver(gh.TagName)
	if err != nil {
		return nil, fmt.Errorf("latest release tag: %w", err)
	}
	assets := map[string]string{}
	for _, a := range gh.Assets {
		assets[a.Name] = a.URL
	}
	raw, ok := assets["release.json"]
	if !ok {
		return nil, errors.New("the latest release has no release.json")
	}
	body, err := s.get(ctx, raw, "application/json", maxReleaseJSON)
	if err != nil {
		return nil, fmt.Errorf("fetch release.json: %w", err)
	}
	rel, err := ParseRelease(body)
	if err != nil {
		return nil, err
	}
	if rel.Version != tag.String() {
		return nil, fmt.Errorf("release.json version %s does not match the tag %s", rel.Version, tag)
	}
	return &Latest{Release: rel, Assets: assets}, nil
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// ---- Status -------------------------------------------------------------------------------------

// Status is what the settings page shows.
type Status struct {
	Binary    BinaryStatus
	Image     ImageStatus
	App       AppStatus
	CheckedAt *time.Time
	Error     string
	// Enabled is the state of the background check.
	Enabled bool
}

// BinaryStatus is the state of the binary channel.
type BinaryStatus struct {
	Current   string
	Latest    string
	Available bool
	CanUpdate bool
	// Reason says why an available update cannot be installed ("" when it can, or when there is none).
	Reason string
	// Override: the running binary is an updated one from the state directory.
	Override bool
	// Installed: an updated binary is stored in the state directory (it runs at the next start).
	Installed bool
	// Reverted: the entrypoint gave up on an updated binary after failed starts and runs the one of the image.
	Reverted bool
}

// ImageStatus is the state of the image channel.
type ImageStatus struct {
	Current   string
	LatestMin string
	Required  bool
}

// AppStatus is the state of the mobile app channel.
type AppStatus struct {
	MinApp string
	Latest string
}

func parseOpt(v string) (Semver, bool) {
	s, err := ParseSemver(v)
	return s, err == nil
}

// Status computes the status from the last stored check; it does no network request.
func (s *Service) Status() Status {
	s.mu.RLock()
	st := s.state
	s.mu.RUnlock()
	out := Status{Error: st.Error, Enabled: s.enabled()}
	if !st.CheckedAt.IsZero() {
		t := st.CheckedAt
		out.CheckedAt = &t
	}
	out.Binary.Current, out.Image.Current = s.cfg.Version, s.cfg.ImageVersion
	out.Binary.Override = s.cfg.Override
	out.Binary.Installed = exists(filepath.Join(s.binDir(), "edrive"))
	out.Binary.Reverted = exists(filepath.Join(s.binDir(), "reverted"))
	if st.Latest == nil {
		return out
	}
	rel := st.Latest.Release
	out.Binary.Latest, out.Image.LatestMin = rel.Version, rel.MinImage
	out.App = AppStatus{MinApp: rel.MinApp, Latest: rel.Version}
	if img, ok := parseOpt(s.cfg.ImageVersion); ok {
		if min, ok := parseOpt(rel.MinImage); ok && img.Compare(min) < 0 {
			out.Image.Required = true
		}
	}
	cur, curOK := parseOpt(s.cfg.Version)
	lat, _ := parseOpt(rel.Version)
	out.Binary.Available = curOK && lat.Compare(cur) > 0
	if out.Binary.Available {
		out.Binary.Reason = s.blocked(rel, st.Latest)
		out.Binary.CanUpdate = out.Binary.Reason == ""
	} else if !curOK {
		out.Binary.Reason = ReasonDevBuild
	}
	return out
}

// blocked returns why the binary of rel cannot be installed here, or "".
func (s *Service) blocked(rel Release, l *Latest) string {
	if s.cfg.ImageVersion == "" {
		return ReasonNotInImage
	}
	platform := s.platform()
	if platform == "" {
		return ReasonPlatform
	}
	if _, ok := rel.Binary[platform]; !ok {
		return ReasonPlatform
	}
	if _, ok := l.Assets["edrive-"+platform]; !ok {
		return ReasonPlatform
	}
	img, ok := parseOpt(s.cfg.ImageVersion)
	if !ok {
		return ReasonImageUnknown
	}
	if min, ok := parseOpt(rel.MinImage); ok && img.Compare(min) < 0 {
		return ReasonImageRequired
	}
	if !s.writable() {
		return ReasonNotWritable
	}
	return ""
}

// platform is the release platform name of this machine, "" when binaries are not published for it.
func (s *Service) platform() string {
	if s.cfg.GOOS != "linux" || (s.cfg.GOARCH != "arm64" && s.cfg.GOARCH != "amd64") {
		return ""
	}
	return "linux-" + s.cfg.GOARCH
}

func (s *Service) writable() bool {
	if err := os.MkdirAll(s.binDir(), 0o750); err != nil {
		return false
	}
	f, err := os.CreateTemp(s.binDir(), ".probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	return os.Remove(name) == nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Alert is a condition worth showing in the sidebar.
type Alert struct {
	ID, Severity, Message string
	// Code and Params make the message translatable; Message is the English fallback.
	Code   string
	Params map[string]any
}

// Alerts derives the alerts from the stored state; it does no network request.
func (s *Service) Alerts() []Alert {
	st := s.Status()
	var out []Alert
	if st.Binary.Reverted {
		out = append(out, Alert{ID: "update.reverted", Severity: "warning",
			Code: "update.reverted", Message: "The updated server binary failed to start several times: the version of the image runs instead."})
	}
	if st.Image.Required {
		out = append(out, Alert{ID: "update.image", Severity: "warning",
			Code: "update.image", Params: map[string]any{"latest": st.Binary.Latest, "image": st.Image.LatestMin, "current": st.Image.Current},
			Message: fmt.Sprintf("Image update required: version %s needs image %s or later (current %s).", st.Binary.Latest, st.Image.LatestMin, st.Image.Current)})
	} else if st.Binary.Available && st.Binary.CanUpdate {
		out = append(out, Alert{ID: "update.binary", Severity: "warning",
			Code: "update.binary", Params: map[string]any{"latest": st.Binary.Latest, "current": st.Binary.Current},
			Message: fmt.Sprintf("Version %s is available (current %s).", st.Binary.Latest, st.Binary.Current)})
	}
	return out
}

// writeFileAtomic writes data to a temporary file next to path and renames it.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
