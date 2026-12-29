package http

import (
	"io"
	nethttp "net/http"
	"time"

	"e-drive/internal/domain"
)

// MobileApp is the Android application shipped with the instance.
type MobileApp interface {
	// MinVersion is the oldest app version the running server still serves.
	MinVersion() string
	Package() (domain.AppPackage, bool)
	// Open opens the APK; domain.ErrNotFound when there is none.
	Open() (io.ReadSeekCloser, domain.AppPackage, error)
}

// Both routes are public (see isPublicAPI): a phone that has no app yet has no credential.
func (d Deps) registerMobileApp(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/app/android", d.androidApp)
	mux.HandleFunc("GET /api/app/android/apk", d.androidAPK)
}

type androidAppJSON struct {
	Available   bool    `json:"available"`
	Version     *string `json:"version"`
	VersionCode *int    `json:"version_code"`
	Size        *int64  `json:"size"`
	SHA256      *string `json:"sha256"`
	MinApp      string  `json:"min_app"`
}

func (d Deps) androidApp(w nethttp.ResponseWriter, _ *nethttp.Request) {
	out := androidAppJSON{MinApp: d.App.MinVersion()}
	if pkg, ok := d.App.Package(); ok {
		out.Available, out.Version, out.VersionCode, out.Size, out.SHA256 = true, &pkg.Version, &pkg.VersionCode, &pkg.Size, &pkg.SHA256
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) androidAPK(w nethttp.ResponseWriter, r *nethttp.Request) {
	f, pkg, err := d.App.Open()
	if err != nil {
		writeError(w, nethttp.StatusNotFound, "app_unavailable", "this server has no Android app to download")
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/vnd.android.package-archive")
	h.Set("Content-Disposition", `attachment; filename="e-drive-`+pkg.Version+`.apk"`) // the version is checked: X.Y.Z
	h.Set("ETag", `"`+pkg.SHA256+`"`)
	h.Set("Cache-Control", "no-cache") // the address stays the same from one version to the next
	nethttp.ServeContent(w, r, "", time.Time{}, f)
}
