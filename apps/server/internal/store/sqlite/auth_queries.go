package sqlite

const (
	qGetAccount     = `SELECT password_hash, totp_secret, totp_last_step, created_at FROM account WHERE id = 1`
	qInsertAccount  = `INSERT INTO account (id, password_hash, totp_secret, totp_last_step, created_at, password_changed_at, totp_enrolled_at) VALUES (1, ?, ?, ?, ?, ?, ?)`
	qCountAccount   = `SELECT COUNT(*) FROM account`
	qAdvanceStep    = `UPDATE account SET totp_last_step = ? WHERE id = 1 AND totp_last_step < ?`
	qInsertRecovery = `INSERT INTO recovery_codes (code_hash) VALUES (?)`
	qUseRecovery    = `UPDATE recovery_codes SET used_at = ? WHERE code_hash = ? AND used_at IS NULL`

	sessionColumns = `id, created_at, last_seen_at, expires_at, user_agent, ip, label`

	qInsertSession  = `INSERT INTO sessions (` + sessionColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?)`
	qGetSession     = `SELECT ` + sessionColumns + ` FROM sessions WHERE id = ?`
	qTouchSession   = `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?`
	qListSessions   = `SELECT ` + sessionColumns + ` FROM sessions ORDER BY created_at DESC, id`
	qDeleteSession  = `DELETE FROM sessions WHERE id = ?`
	qSetPassword    = `UPDATE account SET password_hash = ?, password_changed_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE id = 1`
	qReplaceTOTP    = `UPDATE account SET totp_secret = ?, totp_last_step = ?, totp_enrolled_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE id = 1`
	qCountRecovery  = `SELECT COUNT(*) FROM recovery_codes WHERE used_at IS NULL`
	qDeleteOthers   = `DELETE FROM sessions WHERE id <> ?`
	qDeleteExpired  = `DELETE FROM sessions WHERE expires_at <= ?`
	qDeleteAccount  = `DELETE FROM account`
	qDeleteRecovery = `DELETE FROM recovery_codes`
	qDeleteSessions = `DELETE FROM sessions`
)
