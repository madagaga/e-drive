package http

import "testing"

func TestLogPathHidesLinkTokens(t *testing.T) {
	for in, want := range map[string]string{
		"/p/SECRETTOKEN":         "/p/-",
		"/p/SECRETTOKEN/content": "/p/-/content",
		"/p/SECRETTOKEN/unlock":  "/p/-/unlock",
		"/api/links":             "/api/links",
		"/pub-static/public.css": "/pub-static/public.css",
		"/s/space/p/not-a-link":  "/s/space/p/not-a-link",
	} {
		if got := logPath(in); got != want {
			t.Errorf("logPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanSize(t *testing.T) {
	for in, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 5 << 20: "5.0 MiB", 3 << 30: "3.0 GiB", 1 << 50: "1024.0 TiB"} {
		if got := humanSize(in); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", in, got, want)
		}
	}
}
