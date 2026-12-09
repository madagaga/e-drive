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
