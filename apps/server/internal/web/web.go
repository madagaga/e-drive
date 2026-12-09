// Package web serves the embedded front end (go:embed) with SPA fallback.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p != "" {
			if st, err := fs.Stat(fsys, p); err == nil && !st.IsDir() {
				files.ServeHTTP(w, r)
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
		files.ServeHTTP(w, r2) // serves index.html
	})
}
