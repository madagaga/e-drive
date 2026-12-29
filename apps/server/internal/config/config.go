// Package config loads and validates the configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/auth"
)

const (
	DefaultStateDir = "/var/lib/edrive"
	DefaultDataDir  = "/data"
	DefaultListen   = ":8080"
	// DefaultAppDir is where the image keeps the Android app it serves.
	DefaultAppDir = "/usr/share/edrive/app"

	// DefaultMaxUploadSize is 20 GiB.
	DefaultMaxUploadSize int64 = 20 << 30

	// DefaultScanInterval is the period of the scheduled scan of new spaces.
	DefaultScanInterval = 24 * time.Hour
	// DefaultScanStableAfter is how old a file mtime must be for the file to be indexed.
	DefaultScanStableAfter = 10 * time.Second

	// DefaultLinkMaxDays is the longest validity of a public link.
	DefaultLinkMaxDays = 90
	// DefaultAuditRetention is how long audit events are kept.
	DefaultAuditRetention = 365 * 24 * time.Hour
)

// Config is the typed server configuration.
type Config struct {
	StateDir      string // EDRIVE_STATE_DIR: system database, space databases, tmp
	DataDir       string // EDRIVE_DATA_DIR: root of the mounts
	Listen        string // EDRIVE_LISTEN: HTTP listen address
	MaxUploadSize int64  // EDRIVE_MAX_UPLOAD_SIZE: bytes per uploaded file

	MiniScan        bool          // EDRIVE_MINISCAN: reconcile a folder with the disk when it is opened (default true)
	ScanInterval    time.Duration // EDRIVE_SCAN_INTERVAL: default periodic scan interval of new spaces, 0 = disabled
	ScanStableAfter time.Duration // EDRIVE_SCAN_STABLE_AFTER: files modified more recently are skipped by scans, 0 = off

	// TrustedProxies (EDRIVE_TRUSTED_PROXIES, comma-separated CIDRs or IPs): reverse proxies whose
	// X-Forwarded-For / X-Forwarded-Host headers are honoured. Empty = never trust them.
	TrustedProxies []netip.Prefix
	// InsecureCookies (EDRIVE_INSECURE_COOKIES) drops the Secure flag of the session cookie, for local development over http.
	InsecureCookies bool

	// LinkMaxDays (EDRIVE_LINK_MAX_DAYS) is the longest validity of a public link (default 90).
	LinkMaxDays int
	// AuditRetention (EDRIVE_AUDIT_RETENTION, a duration such as 8760h; 0 = keep forever) is how long
	// audit events are kept (default one year).
	AuditRetention time.Duration

	// ImportDir (EDRIVE_IMPORT_DIR) is the folder files are imported from: archives, folders and files dropped there,
	// or drives the host mounts under it. Normally a read-only mount (/import); empty = no import folder (downloads
	// from a link still work).
	ImportDir string
	// ImportAllowHTTP (EDRIVE_IMPORT_ALLOW_HTTP) accepts http addresses for the downloads of an import (https only by default).
	ImportAllowHTTP bool
	// FederationAllowHTTP (EDRIVE_FEDERATION_ALLOW_HTTP) accepts plain http addresses of other e-drive instances when
	// sharing between instances (https only by default; for a private network or tests).
	FederationAllowHTTP bool
	// ImportMaxDownload (EDRIVE_IMPORT_MAX_DOWNLOAD, bytes) bounds one archive downloaded from an address (default 256 GiB).
	ImportMaxDownload int64

	// UpdateCheck (EDRIVE_UPDATE_CHECK, default true) turns the daily check for new releases on or off.
	UpdateCheck bool
	// ImageVersion (EDRIVE_IMAGE_VERSION, set by the image) is the version of the image; empty outside of it.
	ImageVersion string
	// AppDir (EDRIVE_APP_DIR) holds the Android app served to phones: e-drive.apk and app.json.
	AppDir string
	// BinaryOverride (EDRIVE_BINARY_OVERRIDE, set by the image entrypoint) says that the running binary is an
	// updated one from the state directory.
	BinaryOverride bool

	// EnvSet holds the names of the environment variables that were set (non-empty) when the configuration was
	// loaded. A runtime setting that one of them names is locked: the environment wins over the stored value.
	EnvSet map[string]bool
}

// Load reads the configuration via getenv (e.g. os.Getenv) then validates it.
func Load(getenv func(string) string) (Config, error) {
	envSet := map[string]bool{}
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			envSet[key] = true
			return v
		}
		return def
	}
	c := Config{
		EnvSet:        envSet,
		StateDir:      get("EDRIVE_STATE_DIR", DefaultStateDir),
		DataDir:       get("EDRIVE_DATA_DIR", DefaultDataDir),
		ImportDir:     get("EDRIVE_IMPORT_DIR", ""),
		Listen:        get("EDRIVE_LISTEN", DefaultListen),
		MaxUploadSize: DefaultMaxUploadSize,

		MiniScan:        true,
		ScanInterval:    DefaultScanInterval,
		ScanStableAfter: DefaultScanStableAfter,

		UpdateCheck:    true,
		ImageVersion:   get("EDRIVE_IMAGE_VERSION", ""),
		AppDir:         get("EDRIVE_APP_DIR", DefaultAppDir),
		LinkMaxDays:    DefaultLinkMaxDays,
		AuditRetention: DefaultAuditRetention,
	}
	if v := get("EDRIVE_LINK_MAX_DAYS", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_LINK_MAX_DAYS %q must be a number of days: %w", v, err)
		}
		c.LinkMaxDays = n
	}
	if v := get("EDRIVE_AUDIT_RETENTION", ""); v != "" {
		p, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_AUDIT_RETENTION %q must be a duration such as 8760h or 0: %w", v, err)
		}
		c.AuditRetention = p
	}
	if v := get("EDRIVE_MAX_UPLOAD_SIZE", ""); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_MAX_UPLOAD_SIZE %q must be a number of bytes: %w", v, err)
		}
		c.MaxUploadSize = n
	}
	if v := get("EDRIVE_MINISCAN", ""); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_MINISCAN %q must be true or false: %w", v, err)
		}
		c.MiniScan = b
	}
	for _, d := range []struct {
		key string
		dst *time.Duration
	}{{"EDRIVE_SCAN_INTERVAL", &c.ScanInterval}, {"EDRIVE_SCAN_STABLE_AFTER", &c.ScanStableAfter}} {
		if v := get(d.key, ""); v != "" {
			p, err := time.ParseDuration(v)
			if err != nil {
				return Config{}, fmt.Errorf("%s %q must be a duration such as 24h, 90s or 0: %w", d.key, v, err)
			}
			*d.dst = p
		}
	}
	if v := get("EDRIVE_TRUSTED_PROXIES", ""); v != "" {
		p, err := auth.ParseTrustedProxies(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_TRUSTED_PROXIES: %w", err)
		}
		c.TrustedProxies = p
	}
	if v := get("EDRIVE_IMPORT_ALLOW_HTTP", ""); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_IMPORT_ALLOW_HTTP %q must be true or false: %w", v, err)
		}
		c.ImportAllowHTTP = b
	}
	if v := get("EDRIVE_FEDERATION_ALLOW_HTTP", ""); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_FEDERATION_ALLOW_HTTP %q must be true or false: %w", v, err)
		}
		c.FederationAllowHTTP = b
	}
	if v := get("EDRIVE_IMPORT_MAX_DOWNLOAD", ""); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_IMPORT_MAX_DOWNLOAD %q must be a number of bytes: %w", v, err)
		}
		c.ImportMaxDownload = n
	}
	if v := get("EDRIVE_UPDATE_CHECK", ""); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_UPDATE_CHECK %q must be true or false: %w", v, err)
		}
		c.UpdateCheck = b
	}
	c.BinaryOverride = get("EDRIVE_BINARY_OVERRIDE", "") == "1"
	if v := get("EDRIVE_INSECURE_COOKIES", ""); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("EDRIVE_INSECURE_COOKIES %q must be true or false: %w", v, err)
		}
		c.InsecureCookies = b
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// Validate checks that the configuration is consistent.
func (c Config) Validate() error {
	var errs []error
	if c.StateDir == "" {
		errs = append(errs, errors.New("EDRIVE_STATE_DIR is empty"))
	}
	if c.DataDir == "" {
		errs = append(errs, errors.New("EDRIVE_DATA_DIR is empty"))
	}
	if c.Listen == "" {
		errs = append(errs, errors.New("EDRIVE_LISTEN is empty"))
	} else if !strings.Contains(c.Listen, ":") {
		errs = append(errs, fmt.Errorf("EDRIVE_LISTEN %q must be host:port or :port", c.Listen))
	}
	if c.MaxUploadSize <= 0 {
		errs = append(errs, errors.New("EDRIVE_MAX_UPLOAD_SIZE must be positive"))
	}
	if c.ScanInterval < 0 {
		errs = append(errs, errors.New("EDRIVE_SCAN_INTERVAL must not be negative"))
	}
	if c.ScanStableAfter < 0 {
		errs = append(errs, errors.New("EDRIVE_SCAN_STABLE_AFTER must not be negative"))
	}
	if c.LinkMaxDays != 0 && (c.LinkMaxDays < 1 || c.LinkMaxDays > 3650) {
		errs = append(errs, errors.New("EDRIVE_LINK_MAX_DAYS must be between 1 and 3650"))
	}
	if c.ImportMaxDownload < 0 {
		errs = append(errs, errors.New("EDRIVE_IMPORT_MAX_DOWNLOAD must not be negative"))
	}
	if c.AuditRetention < 0 {
		errs = append(errs, errors.New("EDRIVE_AUDIT_RETENTION must not be negative"))
	}
	return errors.Join(errs...)
}
