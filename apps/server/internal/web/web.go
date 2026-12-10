// Package web serves the embedded front end (go:embed) with SPA fallback.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
)

//go:embed all:dist
var distFS embed.FS

// Handler serves dist/; any unknown path falls back to index.html.
func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err) // dist is embedded: cannot fail
	}
	return spa(sub)
}

func spa(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	var etags sync.Map // path -> strong ETag; embedded files never change at runtime
	// serve sets the cache headers, then lets FileServer answer (it honours If-None-Match with a 304).
	serve := func(w http.ResponseWriter, r *http.Request, name string) {
		h := w.Header()
		switch {
		case strings.HasPrefix(name, "assets/"):
			// Vite fingerprints these file names: the content behind a URL never changes.
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		case name == "index.html":
			h.Set("Cache-Control", "no-cache") // always revalidate so a new build is picked up at once
		default:
			h.Set("Cache-Control", "public, max-age=3600")
		}
		if !strings.HasPrefix(name, "assets/") {
			if v, ok := etags.Load(name); ok {
				h.Set("ETag", v.(string))
			} else if b, err := fs.ReadFile(fsys, name); err == nil {
				sum := sha256.Sum256(b)
				tag := `"` + hex.EncodeToString(sum[:16]) + `"`
				etags.Store(name, tag)
				h.Set("ETag", tag)
			}
		}
		files.ServeHTTP(w, r)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p != "" {
			if st, err := fs.Stat(fsys, p); err == nil && !st.IsDir() {
				serve(w, r, p)
				return
			}
		}
		// A missing static file (/favicon.ico, /robots.txt, /assets/...) is a 404, not the SPA.
		// Deeper paths may be client routes holding file names with dots (/s/<id>/a.txt).
		if strings.HasPrefix(p, "assets/") || (!strings.Contains(p, "/") && path.Ext(p) != "") {
			http.NotFound(w, r)
			return
		}
		if _, err := fs.Stat(fsys, "index.html"); err != nil {
			// Binary compiled without the front end (apps/web not built).
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("e-drive: web interface not included in this binary (build apps/web).\n"))
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		serve(w, r2, "index.html") // serves index.html
	})
}
