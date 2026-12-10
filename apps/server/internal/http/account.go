package http

import (
	"errors"
	nethttp "net/http"
	"time"

	"e-drive/internal/auth"
)

func (d Deps) registerAccount(mux *nethttp.ServeMux) {
	mux.HandleFunc("POST /api/account/password", d.changePassword)
	mux.HandleFunc("GET /api/account/recovery-codes", d.recoveryCodeCount)
	mux.HandleFunc("POST /api/account/recovery-codes", d.regenerateRecoveryCodes)
	mux.HandleFunc("POST /api/account/totp/start", d.totpStart)
	mux.HandleFunc("POST /api/account/totp/confirm", d.totpConfirm)
	mux.HandleFunc("GET /api/account/sessions", d.listSessions)
	mux.HandleFunc("DELETE /api/account/sessions/{id}", d.revokeSession)
	mux.HandleFunc("DELETE /api/account/sessions", d.revokeOtherSessions)
}

// reauthBody is the re-authentication every sensitive operation requires: the
// current password and exactly one of a TOTP code or a recovery code.
type reauthBody struct {
	Password     string `json:"password"`
	TOTPCode     string `json:"totp_code"`
	RecoveryCode string `json:"recovery_code"`
}

func (b reauthBody) valid() bool {
	return b.Password != "" && (b.TOTPCode == "") != (b.RecoveryCode == "")
}

func (b reauthBody) credentials() auth.Credentials {
	return auth.Credentials{Password: b.Password, TOTPCode: b.TOTPCode, RecoveryCode: b.RecoveryCode}
}

func badReauth(w nethttp.ResponseWriter) {
	writeJSON(w, nethttp.StatusBadRequest, map[string]string{
		"error": "password and exactly one of totp_code or recovery_code are required", "code": "reauth_required",
	})
}

// accountFail maps the account-management errors; the rest goes through authFail.
func (d Deps) accountFail(w nethttp.ResponseWriter, r *nethttp.Request, op string, err error) {
	if errors.Is(err, auth.ErrEnrolNotFound) {
		writeError(w, nethttp.StatusNotFound, "setup_not_found", "enrolment not found or expired, start again")
		return
	}
	if errors.Is(err, auth.ErrInvalidCredentials) {
		d.Logger.WarnContext(r.Context(), "failed re-authentication", "op", op, "ip", d.clientIP(r),
			"request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusUnauthorized, "invalid_credentials", "invalid credentials")
		return
	}
	d.authFail(w, r, op, err)
}

func (d Deps) changePassword(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		reauthBody
		NewPassword string `json:"new_password"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	if !req.valid() || req.NewPassword == "" {
		badReauth(w)
		return
	}
	cur, _ := SessionFromContext(r.Context())
	n, err := d.Auth.ChangePassword(r.Context(), d.clientInfo(r), cur.ID, req.credentials(), req.NewPassword)
	if err != nil {
		d.accountFail(w, r, "change_password", err)
		return
	}
	d.Logger.InfoContext(r.Context(), "password changed", "ip", d.clientIP(r), "sessions_revoked", n,
		"request_id", RequestID(r.Context()))
	writeJSON(w, nethttp.StatusOK, map[string]int{"revoked_sessions": n})
}

func (d Deps) recoveryCodeCount(w nethttp.ResponseWriter, r *nethttp.Request) {
	n, err := d.Auth.UnusedRecoveryCodes(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]int{"unused": n})
}

func (d Deps) regenerateRecoveryCodes(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req reauthBody
	if !decodeAuth(w, r, &req) {
		return
	}
	if !req.valid() {
		badReauth(w)
		return
	}
	codes, err := d.Auth.RegenerateRecoveryCodes(r.Context(), d.clientInfo(r), req.credentials())
	if err != nil {
		d.accountFail(w, r, "regenerate_recovery_codes", err)
		return
	}
	d.Logger.InfoContext(r.Context(), "recovery codes regenerated", "ip", d.clientIP(r), "request_id", RequestID(r.Context()))
	writeJSON(w, nethttp.StatusOK, map[string]any{"recovery_codes": codes})
}

func (d Deps) totpStart(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req reauthBody
	if !decodeAuth(w, r, &req) {
		return
	}
	if !req.valid() {
		badReauth(w)
		return
	}
	cur, _ := SessionFromContext(r.Context())
	res, err := d.Auth.StartTOTPEnrol(r.Context(), d.clientInfo(r), cur.ID, req.credentials())
	if err != nil {
		d.accountFail(w, r, "totp_start", err)
		return
	}
	d.Logger.InfoContext(r.Context(), "authenticator re-enrolment started", "ip", d.clientIP(r), "request_id", RequestID(r.Context()))
	writeJSON(w, nethttp.StatusOK, map[string]string{
		"enrol_id": res.EnrolID, "totp_secret": res.TOTPSecret, "otpauth_uri": res.OTPAuthURI,
	})
}

func (d Deps) totpConfirm(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		EnrolID  string `json:"enrol_id"`
		TOTPCode string `json:"totp_code"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	cur, _ := SessionFromContext(r.Context())
	if err := d.Auth.ConfirmTOTPEnrol(r.Context(), d.clientInfo(r), cur.ID, req.EnrolID, req.TOTPCode); err != nil {
		d.accountFail(w, r, "totp_confirm", err)
		return
	}
	d.Logger.InfoContext(r.Context(), "authenticator replaced", "ip", d.clientIP(r), "request_id", RequestID(r.Context()))
	w.WriteHeader(nethttp.StatusNoContent)
}

// sessionJSON never carries the session token: id is the SHA-256 of it, which
// cannot be turned back into a cookie.
type sessionJSON struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	UserAgent  string `json:"user_agent"`
	IP         string `json:"ip"`
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at"`
	ExpiresAt  string `json:"expires_at"`
	Current    bool   `json:"current"`
}

func (d Deps) listSessions(w nethttp.ResponseWriter, r *nethttp.Request) {
	cur, _ := SessionFromContext(r.Context())
	list, err := d.Auth.Sessions(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	items := make([]sessionJSON, 0, len(list))
	for _, s := range list {
		items = append(items, sessionJSON{
			ID: s.ID, Label: s.Label, UserAgent: s.UserAgent, IP: s.IP,
			CreatedAt:  s.CreatedAt.UTC().Format(time.RFC3339),
			LastSeenAt: s.LastSeenAt.UTC().Format(time.RFC3339),
			ExpiresAt:  s.ExpiresAt.UTC().Format(time.RFC3339),
			Current:    s.ID == cur.ID,
		})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": items})
}

func (d Deps) revokeSession(w nethttp.ResponseWriter, r *nethttp.Request) {
	id := r.PathValue("id")
	if err := d.Auth.Revoke(r.Context(), id); err != nil {
		d.fail(w, r, err)
		return
	}
	cur, ok := SessionFromContext(r.Context())
	self := ok && cur.ID == id
	if self {
		d.clearSessionCookie(w)
	}
	d.Logger.InfoContext(r.Context(), "session revoked", "ip", d.clientIP(r), "self", self, "request_id", RequestID(r.Context()))
	w.WriteHeader(nethttp.StatusNoContent)
}

// revokeOtherSessions handles DELETE /api/account/sessions?others=1.
func (d Deps) revokeOtherSessions(w nethttp.ResponseWriter, r *nethttp.Request) {
	if r.URL.Query().Get("others") != "1" {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "only ?others=1 is supported"})
		return
	}
	cur, _ := SessionFromContext(r.Context())
	n, err := d.Auth.RevokeOthers(r.Context(), cur.ID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.Logger.InfoContext(r.Context(), "other sessions revoked", "ip", d.clientIP(r), "count", n, "request_id", RequestID(r.Context()))
	writeJSON(w, nethttp.StatusOK, map[string]int{"revoked_sessions": n})
}
