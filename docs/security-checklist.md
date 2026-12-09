# Security checklist

Every security control of e-drive and how it is verified. "Test" entries are Go tests in `apps/server` (run with
`go test ./...`); "Manual" entries are steps to run on a deployed instance. The design is in PLAN.md §7; the decisions
in §16.1.

Verification status: **Test** controls pass in CI; tick the **Manual** ones when you deploy
(`[ ]` = not done on your instance yet).

## 1. Authentication and sessions

| Control | How it is verified |
|---|---|
| Single owner account, Argon2id password hash (parameters calibrated at start, 19-32 MiB) | Test: `TestArgon2idEncodeVerify`, `TestCalibrate`, `TestValidatePassword` |
| Two-factor TOTP is mandatory; the account cannot exist without it | Test: `TestSetupFlow`, `TestTOTPRFC6238Vectors`, `TestLogin` |
| TOTP codes cannot be replayed (last accepted step is stored atomically) | Test: `TestValidateTOTPWindowAndReuse`, `TestLogin` |
| Recovery codes are single use and only stored hashed | Test: `TestRecoveryCodeSingleUse`, `TestRegenerateRecoveryCodes` |
| First-install setup token (192 bits, memory only, 24 h, consumed by setup) | Test: `TestSetupTokenExpiresAndIsRenewed`, `TestSetupTokenConsumedAfterReset`, `TestSetupBruteForce` |
| Brute-force limiter on login and sensitive account operations (per client address and per account, doubling lockout) | Test: `TestLimiter`, `TestBruteForce429`, `TestAccountRateLimit` |
| Client address only taken from `X-Forwarded-For` behind a declared trusted proxy | Test: `TestClientIP`, `TestForwardedForBruteForceKey` |
| Session cookie `HttpOnly; Secure; SameSite=Lax`, rotated at login, sliding 30 d + absolute 90 d expiry | Test: `TestLoginRotatesSession`, `TestSessionExpiry`, `TestInsecureCookiesOption`, `TestSessionLifecycleAndLabel` |
| Session list, per-device revocation, logout | Test: `TestLogoutAndSessions`, `TestAccountSessions` |
| Password / authenticator / recovery-code changes require re-authentication; a password change signs the other sessions out | Test: `TestChangePassword`, `TestChangePasswordWithRecoveryCode`, `TestTOTPReenrolment` |

## 2. Authorization (L5 exit criterion)

| Control | How it is verified |
|---|---|
| Deny by default: every `/api` route except `version`, `auth/me`, `auth/login`, `auth/setup/*` needs a session | Test: `TestEveryAPIRouteRequiresASession` (routes are read from the sources of the `http` package, so a new route cannot escape it), `TestProtectedAndPublicRoutes`, `TestAccountRoutesNeedSession` |
| The check also holds with a garbage, empty, expired or idle session, a logged-out session, a hash of a session, and a public-link grant or token presented as a session | Test: `TestEveryAPIRouteRequiresASession`, `TestExpiredSessionIsDeniedOnEveryRoute` |
| CSRF: mutating API requests need `X-Requested-With: edrive`; a foreign `Origin` is refused | Test: `TestCSRF`, `TestAccountCSRFAndNoStore`, `TestEveryAPIRouteRequiresASession` (no-header and cross-site cases) |
| A public link opens nothing of the API, whatever path it is asked for | Test: `TestPublicRoutesNeverExposeTheAPI` |
| A grant cookie obtained for one link never opens another | Test: `TestPublicLinkPassword`, `TestGrantIsBoundToTheLink` |
| Path traversal on a folder link (`..`, encoded or doubled, backslashes, NUL, absolute paths, drive letters, reserved names, `.vault`) cannot leave the shared folder | Test: `TestPublicFolderLinkIsConfinedToTheFolder`, `TestCleanRel` |
| File downloads from a space only through the indexed, root-confined storage driver | Test: storage conformance suite (`internal/storage/storagetest`, invalid paths), `TestSymlinkEscapeRejected`, `TestAbsoluteOSPathRejected` |

## 3. Public links

| Control | How it is verified |
|---|---|
| Token is 192 random bits; only its SHA-256 is stored; the full address is shown once (replaceable, never readable) | Test: `TestTokenShape`, `TestPublicLinkStoresOnlyAHashOfTheToken`, `TestPublicLinkRotateRevokeAndList` |
| Expiry is mandatory and bounded (`EDRIVE_LINK_MAX_DAYS`, default 90); expired links answer like unknown ones; the owner can extend them | Test: `TestPublicLinkExpiryAndExtension` |
| Optional password hashed with Argon2id; changing or removing it ends existing grants | Test: `TestPublicLinkPassword`, `TestPublicLinkStoresOnlyAHashOfTheToken` |
| Password attempts are rate limited per link and client address, and, more loosely, per link overall; the lock is not bypassed by a correct password | Test: `TestPublicLinkPasswordRateLimit` |
| No session cookie for visitors: a short-lived (2 h) HMAC-signed grant, `HttpOnly; SameSite=Lax; Secure`, scoped to `/p/<token>` | Test: `TestPublicLinkPassword`, `TestGrantIsBoundToTheLink` |
| Download quota enforced atomically across concurrent requests; range requests count too; HEAD and inline views do not | Test: `TestPublicLinkMaxDownloadsUnderConcurrency`, `TestPublicLinkRangeAndHead`, `TestPublicLinkViewOnly` |
| View-only mode: no attachment download, originals of pictures are never served inline (only metadata-free derivatives) | Test: `TestPublicLinkViewOnly` |
| Links follow the node uuid (rename, move) and die with a trashed or deleted target; a restored file revives its link | Test: `TestPublicFileLinkLifecycle`, `TestPublicFolderLinkIsConfinedToTheFolder` (move), `TestPublicLinkDiesWithItsTarget` |
| Revocation is immediate and permanent | Test: `TestPublicFileLinkLifecycle`, `TestPublicLinkRotateRevokeAndList` |
| One identical 404 page for unknown, malformed, expired, revoked, exhausted and trashed links (no information leak) | Test: `TestPublicFileLinkLifecycle`, `TestPublicLinkMaxDownloadsUnderConcurrency` |
| `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex`, `Cache-Control: no-store` on public pages | Test: `TestPublicLinkHeadersAndNoInlineCode` |
| Public pages carry no script and no inline style (strict CSP applies unchanged) | Test: `TestPublicLinkHeadersAndNoInlineCode` |
| The token never reaches the access log (`/p/-` is logged) | Test: `TestLogPathHidesLinkTokens`. Manual: if Caddy access logs are enabled, use the `log` filter shown in `deploy/Caddyfile` `[ ]` |
| Derivatives (thumbnails, large previews) are re-encoded and stripped of EXIF/GPS (`[...,strip]` in `internal/media/thumbnailer.go`); a picture that is its own "large" version is only served to links that allow the download | Manual (no automated test, vips is optional in CI): share a geotagged photo and check the public preview with `exiftool` `[ ]` |
| **Originals are served unmodified** (metadata included) to visitors allowed to download: documented limit | Manual: known behaviour, see `deploy/README.md` §8 |
| Link inputs validated (unknown node, root of a space, short password, negative quota, bad date, unknown JSON field) | Test: `TestCreateLinkValidation` |

## 4. Audit log

| Control | How it is verified |
|---|---|
| Events recorded: sign-in success and failure, setup, password / authenticator / recovery-code changes, session revocation, space creation and settings, trash / restore / purge / empty, version restore and delete, link create / update / rotate / revoke / access / unlock / download / password failure | Test: `TestAuditLogRecordsTheSecurityEvents` |
| Actor is `owner`, `anonymous` (no session yet) or `link:<id>`; link visitors' addresses are truncated | Test: `TestAuditLogRecordsTheSecurityEvents`, `TestTruncateIP` |
| Secrets (tokens, passwords, codes, cookies) are never written, neither by key (scrubbed) nor by value | Test: `TestAuditLogRecordsTheSecurityEvents`, `TestScrubDropsSecrets` |
| Filters (action prefix, actor, date range) and paging; LIKE wildcards escaped; bad parameters refused | Test: `TestAuditFiltersAndPaging` |
| Retention (`EDRIVE_AUDIT_RETENTION`, default one year) purged hourly | Test: `TestAuditRetentionPurge` |
| The log is append-only through the application (no update or delete route) | Test: `TestEveryAPIRouteRequiresASession` lists the routes: only `GET /api/audit` exists |

## 5. HTTP hardening

| Control | How it is verified |
|---|---|
| Strict CSP (`default-src 'self'`, no inline script or style, `frame-ancestors 'none'`, `object-src 'none'`), `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy` | Test: `TestSecurityHeaders`, `TestPublicLinkHeadersAndNoInlineCode` |
| `Cache-Control: no-store` on authentication and account responses | Test: `TestAccountCSRFAndNoStore` |
| Files shown inline come from an allow-list with a fixed `Content-Type`; HTML, SVG and scripts are always attachments | Test: `TestServeFileInlineIsAllowListed` |
| Panics are recovered, internal errors are not detailed to clients | Test: `TestRecoverer` |
| HSTS and TLS at the reverse proxy (Caddy) | Manual: `curl -sI https://<domain>` shows `Strict-Transport-Security` `[ ]` |
| TLS grade | Manual: run an external TLS scanner against the domain `[ ]` |

## 6. Container and network hardening (`deploy/docker-compose.yml`, `deploy/app/Dockerfile`)

| Control | How it is verified |
|---|---|
| Two networks: `front` (Caddy and egress) and `back` (internal, no Internet); the app is the only service published through Caddy | Manual: `docker network inspect edrive_back --format '{{.Internal}}'` prints `true` `[ ]` |
| Read-only root filesystem for `app` and `caddy`; only the state volume, `/data` mounts and a RAM `/tmp` are writable | Manual: `docker compose exec app touch /x` fails `[ ]` |
| `/tmp` is a tmpfs mounted `noexec,nosuid,nodev` with a size cap | Manual: `docker compose exec app mount \| grep ' /tmp '` `[ ]` |
| `cap_drop: [ALL]`; `app` keeps only `CHOWN`, `SETUID`, `SETGID` for the entrypoint, then runs as `PUID:PGID` with no capability | Manual: `docker compose exec app sh -c 'grep Cap /proc/1/status'` after start-up shows empty effective set for the server process (`pidof edrive`) `[ ]` |
| `no-new-privileges` on both services | Manual: `docker inspect edrive-app-1 --format '{{.HostConfig.SecurityOpt}}'` `[ ]` |
| Process and log limits: `pids_limit`, rotated JSON logs, `init: true` (child reaping), 30 s stop grace; optional `mem_limit` | Manual: `docker inspect` of the app container `[ ]` |
| Health check (`/healthz`) in the image; Caddy waits for a healthy app | Manual: `docker compose ps` shows `healthy` `[ ]` |
| The app is never published on a public interface in the remote-Caddy layout (bound to the VPN address only) | Manual: `ss -ltn` on the host shows 8080 only on the VPN address `[ ]` |
| Spaces are mounted from the host, nothing is written in them (except `.vault/`) and `/data` is not chowned | Manual: `docker compose exec app ls -ln /data/<name>` shows the owners unchanged after start-up `[ ]`; the entrypoint (`deploy/app/entrypoint.sh`) only chowns the state directory |
| Image content: Alpine base, only `vips-tools`, `ffmpeg`, `poppler-utils`, `su-exec` and certificates | Manual: review `deploy/app/Dockerfile`; CI runs Trivy and `govulncheck` (see PLAN §7.8) `[ ]` |
| Residual risk: the entrypoint starts as root to chown the state directory, then drops privileges; run with `user: "UID:GID"` and a pre-chowned state volume to avoid even that | Manual: documented decision `[ ]` |

## 7. Operational

| Control | How it is verified |
|---|---|
| Lost second factor: `edrive auth reset --yes` (needs shell access to the host) re-opens the setup with a new token | Test: `TestSetupTokenConsumedAfterReset`. Manual: run it once on a test instance `[ ]` |
| Backups include the state volume (databases, trash, versions, audit log) | Manual: follow `deploy/README.md` §5 and restore on a spare machine `[ ]` |
| Dependencies kept current (`govulncheck`, Dependabot) | Manual: CI status `[ ]` |
