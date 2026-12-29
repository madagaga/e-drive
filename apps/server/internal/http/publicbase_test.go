package http

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

// The address given to phones (pairing QR code) and to visitors (public links) must be the one of the browser, also
// behind a reverse proxy that is not declared as trusted (the default).
func TestPublicBase(t *testing.T) {
	caddy := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	for name, c := range map[string]struct {
		trusted []netip.Prefix
		headers map[string]string
		want    string
	}{
		"plain http":                    {nil, map[string]string{"Origin": "http://drive.example.com"}, "http://drive.example.com"},
		"no hint":                       {nil, nil, "http://drive.example.com"},
		"undeclared proxy, POST":        {nil, map[string]string{"Origin": "https://drive.example.com"}, "https://drive.example.com"},
		"undeclared proxy, GET":         {nil, map[string]string{"Referer": "https://drive.example.com/settings"}, "https://drive.example.com"},
		"undeclared proxy, header only": {nil, map[string]string{"X-Forwarded-Proto": "https"}, "http://drive.example.com"},
		"another site":                  {nil, map[string]string{"Origin": "https://evil.example.com"}, "http://drive.example.com"},
		"trusted proxy":                 {caddy, map[string]string{"X-Forwarded-Proto": "https"}, "https://drive.example.com"},
		"invalid origin":                {nil, map[string]string{"Origin": "null"}, "http://drive.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://drive.example.com/api/devices/pairings", nil) // from 192.0.2.1
			for k, v := range c.headers {
				r.Header.Set(k, v)
			}
			if got := (Deps{TrustedProxies: c.trusted}).publicBase(r); got != c.want {
				t.Errorf("publicBase = %q, want %q", got, c.want)
			}
		})
	}
}
