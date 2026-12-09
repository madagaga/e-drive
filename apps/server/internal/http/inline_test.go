package http

import (
	"bytes"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

type nopSeekCloser struct{ *bytes.Reader }

func (nopSeekCloser) Close() error { return nil }

func serve(name, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/files?"+query, nil)
	serveFile(rec, req, domain.FileContent{Name: name, ModTime: time.Unix(1, 0), Content: nopSeekCloser{bytes.NewReader([]byte("<html><script>alert(1)</script></html>"))}})
	return rec
}

func TestServeFileInlineIsAllowListed(t *testing.T) {
	cases := []struct {
		name, ctype string
		inline      bool
	}{
		{"a.pdf", "application/pdf", true},
		{"A.PDF", "application/pdf", true},
		{"photo.jpg", "image/jpeg", true},
		{"notes.txt", "text/plain; charset=utf-8", true},
		{"README.md", "text/plain; charset=utf-8", true},
		{"data.csv", "text/plain; charset=utf-8", true},
		{"page.html", "text/plain; charset=utf-8", true}, // shown as source, never rendered
		{"page.htm", "text/plain; charset=utf-8", true},
		{"feed.xml", "text/plain; charset=utf-8", true},
		{"song.mp3", "audio/mpeg", true},
		{"clip.mp4", "video/mp4", true},
		{"logo.svg", "", false},
		{"logo.SVG", "", false},
		{"script.js", "", false},
		{"app.exe", "", false},
		{"noext", "", false},
		{"sheet.xlsx", "", false},
	}
	for _, c := range cases {
		rec := serve(c.name, "inline=1")
		disp := rec.Header().Get("Content-Disposition")
		if c.inline {
			if !strings.HasPrefix(disp, "inline") || rec.Header().Get("Content-Type") != c.ctype {
				t.Errorf("%s: %q %q", c.name, disp, rec.Header().Get("Content-Type"))
			}
		} else if !strings.HasPrefix(disp, "attachment") {
			t.Errorf("%s: disposition %q, want attachment", c.name, disp)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: no nosniff", c.name)
		}
		if rec.Code != nethttp.StatusOK {
			t.Errorf("%s: status %d", c.name, rec.Code)
		}
	}
	// Without inline=1 everything is an attachment.
	if disp := serve("a.pdf", "").Header().Get("Content-Disposition"); !strings.HasPrefix(disp, "attachment") {
		t.Errorf("no inline: %q", disp)
	}
	// Only the PDF gets its own policy.
	if csp := serve("a.pdf", "inline=1").Header().Get("Content-Security-Policy"); csp != pdfCSP {
		t.Errorf("pdf CSP = %q", csp)
	}
	if csp := serve("a.txt", "inline=1").Header().Get("Content-Security-Policy"); csp != "" {
		t.Errorf("text CSP = %q", csp)
	}
	// Ranges still work.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/files?inline=1", nil)
	req.Header.Set("Range", "bytes=0-5")
	serveFile(rec, req, domain.FileContent{Name: "a.txt", ModTime: time.Unix(1, 0), Content: nopSeekCloser{bytes.NewReader([]byte("0123456789"))}})
	if b, _ := io.ReadAll(rec.Body); rec.Code != nethttp.StatusPartialContent || string(b) != "012345" {
		t.Errorf("range: %d %q", rec.Code, b)
	}
}
