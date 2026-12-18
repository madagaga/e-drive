package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	nethttp "net/http"
	"strconv"

	"e-drive/internal/auth"
	"e-drive/internal/domain"
)

// AuthService is what the HTTP layer needs from the authentication use cases.
type AuthService interface {
	SetupRequired(ctx context.Context) (bool, error)
	// EnsureSetupToken (re)generates the first-run token when it is missing or expired.
	EnsureSetupToken(ctx context.Context) (string, bool, error)
	StartSetup(ctx context.Context, ci auth.ClientInfo, token, password string) (auth.SetupStart, error)
	FinishSetup(ctx context.Context, ci auth.ClientInfo, setupID, code string) (auth.LoginResult, error)
	Login(ctx context.Context, ci auth.ClientInfo, c auth.Credentials) (auth.LoginResult, error)
	Authenticate(ctx context.Context, token string) (domain.Session, error)
	Sessions(ctx context.Context) ([]domain.Session, error)
	Revoke(ctx context.Context, id string) error
	RevokeToken(ctx context.Context, token string)

	// Account management (see account.go).
	ChangePassword(ctx context.Context, ci auth.ClientInfo, keepSessionID string, c auth.Credentials, newPassword string) (int, error)
	UnusedRecoveryCodes(ctx context.Context) (int, error)
	RegenerateRecoveryCodes(ctx context.Context, ci auth.ClientInfo, c auth.Credentials) ([]string, error)
	StartTOTPEnrol(ctx context.Context, ci auth.ClientInfo, sessionID string, c auth.Credentials) (auth.TOTPEnrol, error)
	ConfirmTOTPEnrol(ctx context.Context, ci auth.ClientInfo, sessionID, enrolID, code string) error
	RevokeOthers(ctx context.Context, keepID string) (int, error)
}

func isUnauthenticated(err error) bool { return errors.Is(err, domain.ErrUnauthenticated) }

func (d Deps) registerAuth(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/auth/me", d.me)
	mux.HandleFunc("POST /api/auth/setup/start", d.setupStart)
	mux.HandleFunc("POST /api/auth/setup/finish", d.setupFinish)
	mux.HandleFunc("POST /api/auth/login", d.login)
	mux.HandleFunc("POST /api/auth/logout", d.logout)
	d.registerAccount(mux)
}

func (d Deps) clientInfo(r *nethttp.Request) auth.ClientInfo {
	return auth.ClientInfo{IP: d.clientIP(r), UserAgent: r.UserAgent()}
}

// decodeAuth reads a small JSON body (64 KiB at most).
func decodeAuth(w nethttp.ResponseWriter, r *nethttp.Request, v any) bool {
	return decodeLimited(w, r, v, 1<<16)
}

// decodeLimited reads a JSON body of at most limit bytes, rejecting unknown fields.
func decodeLimited(w nethttp.ResponseWriter, r *nethttp.Request, v any, limit int64) bool {
	dec := json.NewDecoder(nethttp.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		msg := "invalid JSON body"
		if errors.Is(err, io.EOF) {
			msg = "empty body"
		}
		writeError(w, nethttp.StatusBadRequest, "invalid_json", msg)
		return false
	}
	return true
}

func (d Deps) setSessionCookie(w nethttp.ResponseWriter, token string, sess domain.Session) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: SessionCookie, Value: token, Path: "/",
		Expires:  sess.CreatedAt.Add(auth.AbsoluteTTL),
		HttpOnly: true, Secure: !d.InsecureCookies, SameSite: nethttp.SameSiteLaxMode,
	})
}

func (d Deps) clearSessionCookie(w nethttp.ResponseWriter) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: !d.InsecureCookies, SameSite: nethttp.SameSiteLaxMode,
	})
}

// authFail maps authentication errors to HTTP responses.
func (d Deps) authFail(w nethttp.ResponseWriter, r *nethttp.Request, op string, err error) {
	ip := d.clientIP(r)
	var rl *auth.RateLimitedError
	var weak *auth.WeakPasswordError
	switch {
	case errors.As(err, &rl):
		secs := int(math.Ceil(rl.RetryAfter.Seconds()))
		d.Logger.WarnContext(r.Context(), "auth rate limited", "op", op, "ip", ip, "retry_after_s", secs,
			"request_id", RequestID(r.Context()))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeJSON(w, nethttp.StatusTooManyRequests, map[string]any{
			"error": "too many failed attempts", "code": "rate_limited", "retry_after_seconds": secs,
		})
	case errors.Is(err, auth.ErrInvalidCredentials):
		d.Logger.WarnContext(r.Context(), "failed login", "ip", ip, "user_agent", r.UserAgent(),
			"request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusUnauthorized, "invalid_credentials", "invalid credentials")
	case errors.Is(err, auth.ErrInvalidSetupToken):
		d.Logger.WarnContext(r.Context(), "invalid setup token", "op", op, "ip", ip, "request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusForbidden, "invalid_setup_token", "invalid or expired setup token")
	case errors.Is(err, auth.ErrSetupNotFound):
		d.Logger.WarnContext(r.Context(), "unknown setup", "op", op, "ip", ip, "request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusNotFound, "setup_not_found", "setup not found or expired, start again")
	case errors.Is(err, auth.ErrInvalidCode):
		d.Logger.WarnContext(r.Context(), "invalid setup code", "op", op, "ip", ip, "request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusBadRequest, "invalid_code", "invalid verification code")
	case errors.As(err, &weak):
		writeError(w, nethttp.StatusBadRequest, "weak_password", weak.Error())
	default:
		d.fail(w, r, err) // ErrConflict -> 409, others -> 500
	}
}

func (d Deps) me(w nethttp.ResponseWriter, r *nethttp.Request) {
	_, isSession := d.session(r)
	if _, isDevice := d.device(r); isSession || isDevice {
		writeJSON(w, nethttp.StatusOK, map[string]bool{"authenticated": true, "setup_required": false})
		return
	}
	// Also refreshes (and logs) the setup token when it expired while the server kept running.
	_, required, err := d.Auth.EnsureSetupToken(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]bool{"authenticated": false, "setup_required": required})
}

func (d Deps) setupStart(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	res, err := d.Auth.StartSetup(r.Context(), d.clientInfo(r), req.Token, req.Password)
	if err != nil {
		d.authFail(w, r, "setup_start", err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]string{
		"setup_id": res.SetupID, "totp_secret": res.TOTPSecret, "otpauth_uri": res.OTPAuthURI,
	})
}

func (d Deps) setupFinish(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		SetupID  string `json:"setup_id"`
		TOTPCode string `json:"totp_code"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	res, err := d.Auth.FinishSetup(r.Context(), d.clientInfo(r), req.SetupID, req.TOTPCode)
	if err != nil {
		d.authFail(w, r, "setup_finish", err)
		return
	}
	d.Logger.InfoContext(r.Context(), "account created", "ip", d.clientIP(r), "request_id", RequestID(r.Context()))
	d.setSessionCookie(w, res.Token, res.Session)
	writeJSON(w, nethttp.StatusOK, map[string]any{"recovery_codes": res.RecoveryCodes})
}

func (d Deps) login(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		Password     string `json:"password"`
		TOTPCode     string `json:"totp_code"`
		RecoveryCode string `json:"recovery_code"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	if req.Password == "" || (req.TOTPCode == "") == (req.RecoveryCode == "") {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "password and exactly one of totp_code or recovery_code are required", "code": "reauth_required",
		})
		return
	}
	res, err := d.Auth.Login(r.Context(), d.clientInfo(r), auth.Credentials{
		Password: req.Password, TOTPCode: req.TOTPCode, RecoveryCode: req.RecoveryCode,
	})
	if err != nil {
		d.authFail(w, r, "login", err)
		return
	}
	if c, err := r.Cookie(SessionCookie); err == nil { // rotation: the previous session ends here
		d.Auth.RevokeToken(r.Context(), c.Value)
	}
	d.Logger.InfoContext(r.Context(), "login", "ip", d.clientIP(r), "request_id", RequestID(r.Context()))
	d.setSessionCookie(w, res.Token, res.Session)
	writeJSON(w, nethttp.StatusOK, map[string]bool{"authenticated": true})
}

func (d Deps) logout(w nethttp.ResponseWriter, r *nethttp.Request) {
	if sess, ok := SessionFromContext(r.Context()); ok {
		if err := d.Auth.Revoke(r.Context(), sess.ID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			d.fail(w, r, err)
			return
		}
	}
	d.clearSessionCookie(w)
	w.WriteHeader(nethttp.StatusNoContent)
}
