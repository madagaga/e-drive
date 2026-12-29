package http

import (
	"context"
	nethttp "net/http"
	"net/url"
	"path"
	"strings"

	"e-drive/internal/auth"
	"e-drive/internal/domain"
	"e-drive/internal/upload"
)

const (
	// SessionCookie is the name of the session cookie.
	SessionCookie = "edrive_session"
	// CSRFHeader and CSRFValue: every mutating /api request must carry this header
	// (a custom header cannot be sent cross-site without a CORS preflight, which
	// this server never allows). tus clients must send it too.
	CSRFHeader = "X-Requested-With"
	CSRFValue  = "edrive"

	contentSecurityPolicy = "default-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; " +
		"style-src 'self'; script-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'"
)

type sessionKey struct{}

// SessionFromContext returns the authenticated session of a request that went through the authz middleware.
func SessionFromContext(ctx context.Context) (domain.Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(domain.Session)
	return s, ok
}

// securityHeaders sets the defensive headers on every response. HSTS is left to the reverse proxy.
func securityHeaders(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		if strings.HasPrefix(r.URL.Path, "/p/") { // public link pages: the URL holds a credential, keep it out of crawlers and Referer
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		}
		if strings.HasPrefix(r.URL.Path, "/api/auth/") || strings.HasPrefix(r.URL.Path, "/api/account/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func isAPIPath(p string) bool { return p == "/api" || strings.HasPrefix(p, "/api/") }

// isPublicAPI lists the only /api routes reachable without a session.
func isPublicAPI(r *nethttp.Request) bool {
	p := r.URL.Path
	if path.Clean(p) != p { // never match a non-canonical path
		return false
	}
	switch {
	case p == "/api/version":
		return r.Method == nethttp.MethodGet || r.Method == nethttp.MethodHead
	case p == "/api/app/android", p == "/api/app/android/apk": // the phone has no app yet, so no credential
		return r.Method == nethttp.MethodGet || r.Method == nethttp.MethodHead
	case p == "/api/auth/me":
		return r.Method == nethttp.MethodGet
	case p == "/api/auth/login", p == "/api/auth/setup/start", p == "/api/auth/setup/finish":
		return r.Method == nethttp.MethodPost
	case p == "/api/devices/pair/claim", p == "/api/devices/pair/poll": // the phone has no credential yet
		return r.Method == nethttp.MethodPost
	}
	return false
}

// isPairingRoute is the claim and poll of a pairing: the phone sends no cookie, so there is no ambient credential
// for a forged request to use and no CSRF header is required (the app is not a browser).
func isPairingRoute(r *nethttp.Request) bool {
	p := r.URL.Path
	return (p == "/api/devices/pair/claim" || p == "/api/devices/pair/poll") && r.Method == nethttp.MethodPost
}

// isBearerRequest reports whether r carries a bearer token. Such a request is authenticated by that token alone
// (never by a cookie), so there is no ambient credential for a cross-site request to ride on.
func isBearerRequest(r *nethttp.Request) bool {
	_, ok := bearerToken(r)
	return ok
}

func isMutating(method string) bool {
	switch method {
	case nethttp.MethodPost, nethttp.MethodPut, nethttp.MethodPatch, nethttp.MethodDelete:
		return true
	}
	return false
}

// requestHost is the host the client used: Host, or the last X-Forwarded-Host
// hop when the peer is a trusted proxy.
func (d Deps) requestHost(r *nethttp.Request) string {
	if auth.PeerTrusted(r.RemoteAddr, d.TrustedProxies) {
		if xfh := r.Header.Get("X-Forwarded-Host"); xfh != "" {
			parts := strings.Split(xfh, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return r.Host
}

// clientIP is the caller address, honouring X-Forwarded-For only behind a trusted proxy.
func (d Deps) clientIP(r *nethttp.Request) string {
	return auth.ClientIP(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), d.TrustedProxies)
}

// csrf protects the mutating /api requests: custom header required and, when
// the browser sends an Origin, it must be the host being served.
func (d Deps) csrf(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if isAPIPath(r.URL.Path) && isMutating(r.Method) && !isBearerRequest(r) && !isPairingRoute(r) {
			ok := r.Header.Get(CSRFHeader) == CSRFValue
			if origin := r.Header.Get("Origin"); ok && origin != "" {
				u, err := url.Parse(origin)
				ok = err == nil && u.Host != "" && strings.EqualFold(u.Host, d.requestHost(r))
			}
			if !ok {
				writeError(w, nethttp.StatusForbidden, "csrf", "csrf")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// authz denies every /api request without a valid session, except the public routes.
func (d Deps) authz(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if !isAPIPath(r.URL.Path) || isPublicAPI(r) {
			next.ServeHTTP(w, r)
			return
		}
		if isBearerRequest(r) { // a device token: nothing else is looked at
			dev, ok := d.device(r)
			if !ok {
				writeError(w, nethttp.StatusUnauthorized, "unauthenticated", "unauthenticated")
				return
			}
			if deviceForbidden(r, dev) {
				writeError(w, nethttp.StatusForbidden, "forbidden_for_device", "this operation needs a browser session")
				return
			}
			ctx := upload.KeepExisting(context.WithValue(r.Context(), deviceKey{}, dev))
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		sess, ok := d.session(r)
		if !ok {
			writeError(w, nethttp.StatusUnauthorized, "unauthenticated", "unauthenticated")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, sess)))
	})
}

// session resolves the cookie of r. Store failures are logged and treated as unauthenticated.
func (d Deps) session(r *nethttp.Request) (domain.Session, bool) {
	c, err := r.Cookie(SessionCookie)
	if err != nil || c.Value == "" {
		return domain.Session{}, false
	}
	sess, err := d.Auth.Authenticate(r.Context(), c.Value)
	if err != nil {
		if !isUnauthenticated(err) {
			d.Logger.ErrorContext(r.Context(), "authenticate", "err", err, "request_id", RequestID(r.Context()))
		}
		return domain.Session{}, false
	}
	return sess, true
}
