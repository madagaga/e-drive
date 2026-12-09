package audit

import (
	"strings"
	"testing"
)

func TestTruncateIP(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.77":                     "203.0.113.0",
		"::ffff:198.51.100.9":              "198.51.100.0",
		"2001:db8:1234:5678:9abc:def0:1:2": "2001:db8:1234::",
		"not an ip":                        "",
		"":                                 "",
	} {
		if got := TruncateIP(in); got != want {
			t.Errorf("TruncateIP(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScrubDropsSecrets(t *testing.T) {
	in := map[string]any{
		"password": "x", "New_Password": "x", "link_token": "x", "totp_code": "x", "recovery_code": "x", "Cookie": "x",
		"secret": "x", "password_hash": "x", "Authorization": "x",
		"name": "report.txt", "size": 3, "expires_at": "2030-01-01T00:00:00Z",
	}
	out := Scrub(in)
	if len(out) != 3 || out["name"] != "report.txt" {
		t.Fatalf("Scrub = %v", out)
	}
	if got := encodeDetails(in); strings.Contains(got, "x\"") && strings.Contains(got, "password") {
		t.Fatalf("details: %s", got)
	}
	if encodeDetails(nil) != "{}" {
		t.Fatal("empty details")
	}
	if got := encodeDetails(map[string]any{"big": strings.Repeat("a", 5000)}); got != `{"truncated":true}` {
		t.Fatalf("oversized details: %.40s", got)
	}
}
