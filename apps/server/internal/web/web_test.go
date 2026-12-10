package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestSPAFallback(t *testing.T) {
	h := spa(fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html>app")},
		"favicon.svg":     {Data: []byte("<svg/>")},
		"assets/app-1.js": {Data: []byte("js")},
	})
	cases := []struct {
		path string
		want int
		spa  bool
	}{
		{"/", 200, true},
		{"/favicon.svg", 200, false},
		{"/assets/app-1.js", 200, false},
		{"/favicon.ico", 404, false},
		{"/robots.txt", 404, false},
		{"/assets/old-0.js", 404, false},
		{"/login", 200, true},
		{"/s/abc/Docs/report.pdf", 200, true},
		{"/s/abc/Photos.2026", 200, true},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.path, rec.Code, c.want)
		}
		if got := rec.Body.String() == "<!doctype html>app"; c.want == 200 && got != c.spa {
			t.Errorf("%s: served index = %v, want %v", c.path, got, c.spa)
		}
	}
}

func TestCacheHeaders(t *testing.T) {
	h := spa(fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html>app")},
		"favicon.svg":     {Data: []byte("<svg/>")},
		"assets/app-1.js": {Data: []byte("js")},
	})
	get := func(path, inm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if inm != "" {
			req.Header.Set("If-None-Match", inm)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	cases := []struct{ path, cc string }{
		{"/assets/app-1.js", "public, max-age=31536000, immutable"},
		{"/", "no-cache"},
		{"/login", "no-cache"},
		{"/favicon.svg", "public, max-age=3600"},
	}
	for _, c := range cases {
		rec := get(c.path, "")
		if got := rec.Header().Get("Cache-Control"); got != c.cc {
			t.Errorf("%s: Cache-Control %q, want %q", c.path, got, c.cc)
		}
		if c.path != "/assets/app-1.js" {
			etag := rec.Header().Get("ETag")
			if etag == "" {
				t.Errorf("%s: no ETag", c.path)
				continue
			}
			if r2 := get(c.path, etag); r2.Code != http.StatusNotModified || r2.Body.Len() != 0 {
				t.Errorf("%s: revalidation status %d, want 304", c.path, r2.Code)
			}
		}
	}
	if rec := get("/robots.txt", ""); rec.Header().Get("Cache-Control") != "" {
		t.Errorf("404 must not carry a cache policy")
	}
}
