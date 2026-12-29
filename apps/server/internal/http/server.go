// Package http exposes the HTTP API. It knows nothing about persistence: it
// receives interfaces.
package http

import (
	"context"
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"net/netip"

	"e-drive/internal/audit"
	"e-drive/internal/browse"
	"e-drive/internal/domain"
	"e-drive/internal/photos"
	"e-drive/internal/search"
)

// InstanceStore provides the instance identity.
type InstanceStore interface {
	Instance(ctx context.Context) (domain.Instance, error)
}

// Deps groups the router dependencies.
type Deps struct {
	Version string
	Store   InstanceStore
	Web     nethttp.Handler // SPA front end (catch-all)
	Logger  *slog.Logger

	Auth AuthService // required: every /api route except the public ones needs a session
	// TrustedProxies are the reverse proxies whose X-Forwarded-For / X-Forwarded-Host are honoured.
	TrustedProxies []netip.Prefix
	// InsecureCookies drops the Secure flag of the session cookie (local development over http).
	InsecureCookies bool

	Spaces  SpaceService    // optional: enables /api/spaces routes
	Uploads nethttp.Handler // optional: tus endpoint, mounted at UploadsPath
	Search  search.Searcher // optional: enables /api/search and /api/favorites
	Media   MediaService    // optional: enables the thumbnail endpoint
	Photos  photos.Service  // optional: enables /api/photos
	Browse  browse.Service  // optional: enables /api/stats/kinds, /api/recent and /api/browse
	Albums  AlbumService    // optional: enables /api/albums

	Duplicates DuplicatesService // optional: enables /api/duplicates and /api/hidden
	Jobs       JobService        // optional: enables /api/jobs and runs the bulk trash and duplicates actions in the background
	Links      LinkService       // optional: enables /api/links and the public pages under /p/
	// Devices pairs the mobile apps and authenticates their bearer tokens; optional: enables /api/devices.
	Devices DeviceService
	// Content answers POST /api/uploads/check (which content hashes are already stored); optional.
	Content domain.ContentIndex
	Audit   *audit.Log // optional: records the security events and enables /api/audit

	Profiles domain.ProfileStore // optional: enables GET and PATCH /api/account
	Settings SettingsService     // optional: enables /api/settings
	Admin    AdminService        // optional: enables /api/system, /api/storage, /api/alerts and the space diagnostics
	Backup   BackupService       // optional: enables /api/backup
	Import   ImportService       // optional: enables /api/imports
	Update   UpdateService       // optional: enables /api/admin/updates
	// Notifications is the in-app notification center; optional: enables /api/notifications.
	Notifications NotificationService
	// Federation enables sharing between e-drive instances: /.well-known/edrive, /fed/v1, /api/remote-disks and
	// /api/peer-grants. Optional.
	Federation FederationService
	// FederationMaxUpload is the live limit of the size of an upload by a peer.
	FederationMaxUpload func() int64
	// Licenses is the Markdown text of the third-party notices; optional: enables GET /api/licenses.
	Licenses string
	// App is the Android application shipped with the instance; optional: enables /api/app/android.
	App MobileApp
}

// UploadsPath is where the tus upload handler is mounted.
const UploadsPath = "/api/uploads/"

// NewHandler builds the complete router with its middlewares.
func NewHandler(d Deps) nethttp.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Auth == nil {
		panic("http: Deps.Auth is required")
	}
	mux := nethttp.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		writeJSON(w, nethttp.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/version", d.version)
	if d.Licenses != "" {
		mux.HandleFunc("GET /api/licenses", func(w nethttp.ResponseWriter, r *nethttp.Request) {
			// text/plain so that a browser shows it instead of downloading a .md file.
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(d.Licenses))
		})
	}
	d.registerAuth(mux)
	if d.App != nil {
		d.registerMobileApp(mux)
	}
	if d.Devices != nil {
		d.registerDevices(mux)
	}
	if d.Spaces != nil {
		d.registerSpaces(mux)
	}
	if d.Search != nil {
		d.registerSearch(mux)
	}
	if d.Photos != nil {
		d.registerPhotos(mux)
	}
	if d.Browse != nil {
		d.registerBrowse(mux)
	}
	if d.Albums != nil {
		d.registerAlbums(mux)
	}
	if d.Jobs != nil {
		d.registerJobs(mux)
	}
	if d.Duplicates != nil {
		d.registerDuplicates(mux)
	}
	if d.Links != nil {
		d.registerLinks(mux)
		d.registerPublic(mux)
	}
	if d.Audit != nil {
		d.registerAudit(mux)
	}
	if d.Federation != nil {
		d.registerFederation(mux)
	}
	if d.Profiles != nil {
		d.registerProfile(mux)
	}
	if d.Backup != nil {
		d.registerBackup(mux)
	}
	if d.Import != nil {
		d.registerImports(mux)
	}
	if d.Update != nil {
		d.registerUpdates(mux)
	}
	if d.Notifications != nil {
		d.registerNotifications(mux)
	}
	if d.Admin != nil {
		d.registerAdmin(mux)
	}
	if d.Uploads != nil {
		// Authenticated like every other /api route (see authz); tus clients must send X-Requested-With.
		mux.Handle(UploadsPath, nethttp.StripPrefix(UploadsPath, d.Uploads))
	}
	mux.HandleFunc("/api/", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		writeError(w, nethttp.StatusNotFound, "not_found", "not found")
	})
	if d.Web != nil {
		mux.Handle("/", d.Web)
	}
	// Outermost first. authz denies by default: only the routes listed in isPublicAPI skip the session check.
	return chain(d.audited(mux), requestID, securityHeaders, accessLog(d.Logger), recoverer(d.Logger), d.csrf, d.authz)
}

func (d Deps) version(w nethttp.ResponseWriter, r *nethttp.Request) {
	inst, err := d.Store.Instance(r.Context())
	if err != nil {
		d.Logger.ErrorContext(r.Context(), "load instance", "err", err, "request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusInternalServerError, "internal", "internal error")
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]string{"version": d.Version, "instance_id": inst.ID})
}

// writeError answers with the error shape of the API: error is the English message (also the fallback of a client
// that does not know the code) and code the stable identifier that clients translate.
func writeError(w nethttp.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

func writeJSON(w nethttp.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
