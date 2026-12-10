# Code review — e-drive

## Status

Review made at commit `4fbcb20`. Fixes are tracked in the branches `fix/drive-reveal`, `fix/server-hardening`,
`perf/static-cache`, `fix/i18n-leftovers` and `fix/web-small`. S3 is largely addressed by stable error codes
(`feature/server-i18n`). Findings below are reported as they were at the time of the review.

**Date**: 10 December 2026
**Revision**: `main` @ `4fbcb20` ("Merge pull request #13 from madagaga/fix/sbom-action-tag"), clean working tree
**Scope**: whole repository — `apps/server` (Go), `apps/web` (Vue 3 + TS), `api/openapi.yaml`, `deploy/`, `.github/`, `docs/`
**Nature**: reading and verification review. **No code was changed**; this document is the only file added.

---

## 1. Summary

Quality is well above average for a project of this size: layering is actually respected, errors are typed and wrapped
with `%w`, intent comments are numerous and accurate, and above all security is designed in by default (deny by default
on authentication, strict CSP, SSRF guards, path sanitisation, atomic writes). All automatic checks pass: `go vet`,
`go test`, `bun run typecheck`, `bun run test` (33 files / 426 tests), and the OpenAPI specification covers every
registered HTTP route.

No blocking flaw was found. The main remaining security risk is latent (the `.vault` folder, see §3.2 S1), and the most
concrete defects are elsewhere: **a functional regression in the front end** (`?select=` loses the selection and loads
twice), **a `Flusher` that does not pass through the middleware** (the 202 response of an update may never reach the
client), and **no cache headers on the embedded assets** (every visit re-downloads the whole bundle, which hurts on a
Pi 3 and on mobile).

### Top 5 actions

| # | Severity | Where | Finding |
|---|---|---|---|
| M1 | **Major** | `apps/web/src/views/DriveView.vue:86-107` | "Reveal from search/a favourite" loses the selection and triggers a second load |
| M2 | Medium | `internal/http/middleware.go:41-63` + `internal/http/updates.go:88,101` | `*statusWriter` does not implement `Flush`: the `w.(http.Flusher)` assertion is always false |
| M3 | Medium | `internal/web/web.go:24-51` | No `Cache-Control`/`ETag` on the embedded front end |
| M4 | Medium | `.github/workflows/ci.yml:33-34` | No test runs under `-race` although the server is heavily concurrent |
| M5 | Medium | `apps/web/src/api/tus.ts:159-287` | Upload error messages are in English, shown as is in the French UI |

---

## 2. Method

1. Targeted reading of risk areas: `internal/http` (authz, CSRF, headers), `internal/auth`, `internal/space`,
   `internal/storage/local`, `internal/upload`, `internal/importer`, `internal/update`, `internal/backup`,
   `internal/store/sqlite`, `internal/media`, `internal/scan`, `cmd/edrive`, then `apps/web/src` (API client, i18n,
   main views) and `deploy/`, `.github/`.
2. Running the repository checks: `go vet ./...`, `go test ./...`, `go test -cover ./...`,
   `bun run typecheck`, `bun run test`.
3. Mechanical comparison of registered routes (`mux.HandleFunc`) with the paths of `api/openapi.yaml`.
4. Two assisted reviews (front end, services) in which **every material finding was re-verified line by line** before
   being retained here; several claims were dropped after verification (for example the `<h2>` elements inside the
   `listbox` of `DriveView` carry `role="presentation"`, which is correct).

### Volumes

| Item | Files | Lines |
|---|---|---|
| Go (`apps/server`, excluding `internal/web/dist`) | 259 | 52,570 |
| of which Go tests | 92 | 19,824 |
| Front end (`apps/web/src`, `.ts` + `.vue`) | 189 | 29,244 |
| of which front-end tests | 33 | 426 tests |
| `api/openapi.yaml` | 1 | 5,858 (101 paths) |

---

## 3. Security

### 3.1 What is solid (verified)

- **Deny by default**: `NewHandler` chains `audited → requestID → securityHeaders → accessLog → recoverer → csrf →
  authz` (`internal/http/server.go:134`) and `authz` only lets through the `isPublicAPI` allow-list
  (`internal/http/authmw.go`). Any new route is therefore protected by construction.
- **CSRF**: mandatory `X-Requested-With` header + `Origin` check (`authmw.go:100-113`), session cookie
  `HttpOnly; Secure; SameSite=Lax` (`internal/http/auth.go:69-80`), no token in `localStorage` on the front end.
- **Strict CSP** and an allow-list of inline types (`internal/http/authmw.go`, `media.go`), `X-Content-Type-Options`,
  `Referrer-Policy`, `frame-ancestors 'none'`.
- **Passwords**: Argon2id calibrated at start-up (19-32 MiB) with a concurrency semaphore
  (`internal/auth/password.go`), mandatory TOTP, single-use recovery codes stored hashed, a 192-bit install token held
  in memory only (`internal/auth/service.go`), per-IP and per-account limiter (`internal/auth/limiter.go`).
- **Anti-SSRF**: `internal/importer/netguard.go` — no proxy, all resolved IPs validated, revalidation on every
  redirect; same policy on the update path (`internal/update/release.go`, `apply.go`) with SHA-256 verification.
- **Paths**: `storage/local` cleans, resolves and refuses any escape through a symbolic link
  (`internal/storage/local/local.go`); `space.NormalizePath` / `ValidateFilename` reject `..`, separators, control
  characters and reserved names (`internal/space/space.go:406-425`); case collisions are detected
  (`internal/space/names.go`).
- **Secrets**: link tokens hashed with SHA-256, grant cookies signed with HMAC, audit log with retention and redaction
  of sensitive keys (`internal/audit/audit.go`).
- **SSH backup**: ed25519 key generated locally, `known_hosts` with key-change detection, host and user validated by
  regular expression (`internal/backup/paths.go:104-117`), `exec.Command` without a shell.

### 3.2 Findings

**S1 — `OpenFile` does not check the reserved folder (latent).** `internal/space/space.go:386-403`: `reserved()` is
only called on write paths (`mutate.go:155`, `trash.go:48`). Reads go through the driver directly. Today there is no
exposure (`.vault` is never indexed — `internal/scan/scan.go:69-71` — and does not exist yet), but the day the vault
arrives, `GET /api/spaces/{id}/nodes?path=/.vault/...` will read its content.
*Fix*: call `reserved(logical)` at the top of `OpenFile`, `Browse` and `Trash`, as `links.go:466,515` already does.

**S2 — Windows reserved names not rejected.** `ValidateFilename` (`space.go:406`) accepts `CON`, `PRN`, `AUX`, `NUL`,
`COM1`… and names ending with a dot or a space, although the development machine is Windows and the repository
explicitly targets SMB shares. A file named like this will be impossible to create/delete on the Windows side.
*Fix*: a set of reserved names + `strings.TrimRight(name, ". ")` in `ValidateFilename`.

**S3 — JSON error messages returned as is.** `decode()` (`internal/http/*.go`) returns `err.Error()` to the client.
On a single-user instance the risk is negligible (the user is the attacker, and the errors contain no secret), but it
freezes the message format and complicates client-side i18n.
*Fix*: return a stable code (`{"error":"invalid_request","field":"…"}`) and keep the detail in the logs.

**C6 — Network surface.** `nethttp.Server` only sets `ReadHeaderTimeout: 10s` (`internal/app/app.go:502-506`).
There is no `IdleTimeout`: idle keep-alive connections live forever. Behind Caddy and with a single user the impact is
low, but it is a free line.
*Fix*: `IdleTimeout: 120 * time.Second` (and document why `ReadTimeout`/`WriteTimeout` stay at zero: tus and large
transfers).

---

## 4. Correctness and concurrency

The structuring invariants are good: a single SQLite write connection + WAL + a pool of 4 readers
(`internal/store/sqlite/sqlite.go`), `busy_timeout`, embedded goose migrations, per-space locks (`space.lock`,
`scanservice.go:69`), graceful shutdown with a per-service budget (`app.go:403-463`), `context.Context` everywhere,
`exec.CommandContext` + `WaitDelay` on all external tools.

**M2 — `Flusher` lost by the middleware (real bug).** `accessLog` wraps the `ResponseWriter` in `*statusWriter`
(`middleware.go:41-63`), which exposes neither `Flush` nor `Hijack`. But `updateBinary`/`revertBinary` test
`w.(nethttp.Flusher)` (`internal/http/updates.go:88,101`): the assertion is **always false**, the 202 is not flushed
before `Restart()`, and the client may get a dropped connection instead of the confirmation. The existing `Unwrap()`
saves `http.ResponseController` (hence tusd), but not type assertions.
*Fix*: add `func (w *statusWriter) Flush() { http.NewResponseController(w.ResponseWriter).Flush() }` (or
`if f, ok := w.ResponseWriter.(http.Flusher); ok { f.Flush() }`), plus a test checking that the handler sees a
`Flusher`.

**C3 — Strictly sequential bulk updates.** `DriveView.vue:330-351,519-539,541-567`: favourites, moves and trash loop
with one `await`ed call per item. The failure report is correct (counters, first error, "undo" action), but on a
selection of several hundred entries the duration grows linearly.
*Fix*: bounded concurrency (4-6 requests in flight) keeping the same summary.

**C7 — Wait loops with `time.After`.** `internal/http/public.go:428-442` (25 × 200 ms) and
`internal/media/service.go:549-559` (25 ms) create a new timer on every iteration. The loops are bounded, so the
effect is marginal; a reused `time.NewTimer` would simply be cleaner.

**C2 — `Lightbox` leaves probes running.** `components/Lightbox.vue:207-241`: the loop waiting for the "large"
version (202 → retry) only stops on `alive`/`generation`, and `generation` is only incremented when the lightbox
closes (`resetCache()`, `:198-204`, called at `:124` and `:751`). Navigating quickly between photos therefore leaves
active probes (up to 60 attempts, delay capped at 2 s — about 2 min) for images already left, and those probes
re-trigger derivative generation at "on-demand" priority on the server.
*Fix*: increment the generation on every `item` change, not only on close.

---

## 5. Performance and Pi 3 target

Favourable points, verified: image worker sized by `GOMAXPROCS/2` (sensitive to container limits, not `NumCPU` —
`internal/media/service.go:41-84`), `VIPS_CONCURRENCY=1` per tool (`thumbnailer.go:231`), queue priority
`on-demand > recent > backfill` (`internal/media/queue.go`), SQLite write batches (`store/sqlite/nodes.go:335-348`),
targeted indexes (partial `media_timeline`, FTS5 with prefixes `2 3`), `content-visibility: auto` on items
(`components/NodeItem.vue:78`), virtualised photo timeline (`lib/photoLayout.ts`).

**P1 — No HTTP cache on the embedded front end.** `internal/web/web.go:24-51` serves `dist/` through
`http.FileServerFS` without `Cache-Control`. Files of an `embed.FS` have a zero modification time: no `Last-Modified`,
no `ETag`. Consequence: on every visit, `index.html` **and all Vite-hashed assets** are fully re-downloaded. On a Pi 3
(and on mobile) this is the first optimisation to make.
*Fix*: `assets/*` → `Cache-Control: public, max-age=31536000, immutable`; `index.html` → `no-cache`; serve once with
an `ETag` derived from the build hash.

**P2 — Folders are not virtualised.** `DriveView.vue:819-867` renders one component per entry; a folder with several
thousand files creates as many DOM nodes. `content-visibility` limits painting, not memory.
*Fix*: reuse the `lib/photoLayout.ts` approach for grid mode above a threshold.

**P3 — O(n) keyboard navigation with forced layout.** `DriveView.vue:169-192`: `verticalTarget()` calls
`getBoundingClientRect()` on every `[data-id]` at each arrow key. On a large folder the keyboard becomes jerky.
*Fix*: memoise positions on load/resize (a single `ResizeObserver`).

**P4 — `DuplicatesView` recomputes in the template.** `DuplicatesView.vue:314`: `g.members.find(m => m.suggested)`
is evaluated several times per row and per render. A `computed` (or a precomputed field) is enough.

---

## 6. Front end (Vue 3 + TS)

**Stack matches the brief**: no Pinia, no Tailwind, no UI kit; dependencies limited to `vue` and `qrcode-generator`.
Clean security: no `v-html`/`innerHTML`, `window.open(..., 'noopener')` (`lib/openNode.ts:24`), CSRF +
`credentials: 'same-origin'`, request cancellation through `AbortController` (`DriveView.load`, `lib/pager.ts`),
correct teardown of timers/rAF/`ResizeObserver` in `PhotosView`.

**F1 — "Reveal the item" regression (Major).** `views/DriveView.vue:86-95`: `applyPendingSelect()` reads `?select=`,
then calls `navigate(driveUrl(spaceId, path), {replace: true})` **without** `select`. The watcher at `:97-107` sees
`props.select` become `undefined`, resets `sel.value = emptySelection` and relaunches `load()` — so the selection set
just before (`:92`) is overwritten, and the list is loaded twice. User path: search → click on a result, or favourite
→ "show in folder".
*Fix*: keep the identifier in local state (not in the URL), navigate **then** select after loading; or make the
watcher ignore an `x → undefined` transition.

**F2 — Untranslated upload messages.** `api/tus.ts:159-287` builds English messages (`'Your session has expired'`,
`'The file is larger than the server allows'`, `` `Upload ${step} failed (HTTP ${s})` ``). They are stored in
`it.error` (`composables/useUploads.ts:64`) and shown as is (`components/UploadPanel.vue:39`). This is a visible
regression of the recently shipped i18n.
*Fix*: carry a code (`{code: 'session_expired'}`) or an i18n key in `TusError` and translate at display time.

**F3 — Other English leaks.** `composables/useSpaces.ts:16` (raw message + `'Failed to load spaces'`),
`lib/imports.ts:206-208` (unknown phase shown as is), `lib/backup.ts:137` (server phase interpolated),
`api/client.ts:156` (fallback on `e.message`).

**F4 — Hand-written API types.** `api/client.ts:1-2` and `api/types.ts:1` carry a `// TODO: generate from
api/openapi.yaml`. CI does generate the TS and Dart clients, but discards the result: nothing detects drift between
`api/types.ts` and the specification (the schemas cross-checked were correct at this date).
*Fix*: generate `types.ts` in a job and fail on diff, as is done for `THIRD_PARTY_NOTICES.md`.

**F5 — Component size.** `Lightbox.vue` 1,299 lines, `DriveView.vue` 1,126, `PhotosView.vue` 781,
`DuplicatesView.vue` 745. Not a defect in itself (the split into `lib/` and `composables/` is good), but `DriveView`
combines navigation, selection, sorting, drag and drop and bulk actions: this is where bugs live.

**F6 — Missing view tests.** No `.test.ts` for `DriveView`, `DuplicatesView`, `InboxView`, `ImportView`,
`UploadPanel`, `ContextMenu`, `NotificationBell`, nor the settings tabs. Yet F1 and F2 are exactly the class of bug a
view test catches. The covered areas (`Lightbox`, `PhotosView`, `HitList`, `NodeThumb`, `lib/*`, a11y suites) are well
covered.

---

## 7. Tests and CI

**What is good**: `go vet` + `go test` on amd64 **and** arm64; a dedicated job installs `rsync`, `ffmpeg`,
`libvips-tools`, `poppler-utils` so that tests that skip without tools actually run; `govulncheck` and `gosec` (high
severity, medium confidence); blocking `bun audit --prod`; check that the OpenAPI client generates (TS and Dart,
pinned image version); check that `THIRD_PARTY_NOTICES.md` is up to date; `actionlint`.

**T1 — No `-race` (Medium).** `ci.yml:33-34`: `go test ./...` without `-race`, although the code is heavily
concurrent (SQLite writer/reader pool, media workers, scans, limiter, priority queue). The `internal/app`
integration tests (54 s) are the right place to enable it.
*Fix*: a `go test -race ./...` job (at least on `internal/app`, `internal/store/sqlite`, `internal/media`).

**T2 — Misleading measured coverage.** `go test -cover ./...` gives `scan` 0%, `search` 0%, `albums` 0%,
`space` 4.6%, `http` 9.5%, `store/sqlite` 27.7%, although these packages are exercised by the `internal/app`
integration tests (`scan_test.go`, `search_test.go`, `albums_test.go`, `links_test.go`…). The real figure is much
better, but nobody sees it.
*Fix*: `go test -coverpkg=./... ./internal/app/` in a dedicated job (or merging profiles) and a low but non-zero
threshold on the domain packages.

**T3 — No linter beyond `go vet`.** No `golangci-lint`/`staticcheck`: unchecked errors, `defer` in loops and risky
conversions are only caught by review. `gosec` excludes `G115` (deliberate and documented).

**T4 — No front-end lint.** `typecheck` and `vitest` are there, but neither ESLint nor Prettier: style is maintained
by hand. Acceptable given the size, to be watched.

---

## 8. Documentation and operations

- The project plan as source of truth, a short and operational `CLAUDE.md`, `docs/security-checklist.md` aligned with
  the real tests (the test names cited exist), `docs/adr/` for the media decisions — rare and valuable.
- A serious `deploy/`: multi-stage image with native cross-compilation, `entrypoint.sh` that drops privileges
  (PUID/PGID/UMASK), binary rollback mechanism (`failures` counter, `reverted` marker), read-only `compose` with
  `cap_drop: ALL`, `pids_limit`, bounded JSON logs, `stop_grace_period: 30s`.
- An honest `README.md` about the project state ("not ready for real data"), a hand-written and complete
  `api/openapi.yaml` (101 paths for 119 registered routes: only `/` and `/pub-static/public.css` are missing, which is
  expected).
- Only a clear version/release note is missing (there is no `CHANGELOG`) — inconsequential at this stage.

---

## 9. Prioritised findings

| # | Severity | Location | Finding | Fix |
|---|---|---|---|---|
| M1 | Major | `apps/web/src/views/DriveView.vue:86-107` | `?select=` overwritten then reloaded: selection lost + duplicate request | Select after navigation, or ignore the transition to `undefined` |
| M2 | Medium | `internal/http/middleware.go:41-63`, `updates.go:88,101` | `statusWriter` without `Flush`: the update 202 may not be sent | Add `Flush()` to the wrapper + test |
| M3 | Medium | `internal/web/web.go:24-51` | No cache/ETag: whole bundle re-downloaded on every visit | `immutable` on `assets/`, `no-cache` on `index.html` |
| M4 | Medium | `.github/workflows/ci.yml:33-34` | No `-race` test on a very concurrent server | Targeted `-race` job |
| M5 | Medium | `apps/web/src/api/tus.ts:159-287` | Upload errors in English in the French UI | Error codes + i18n |
| S1 | Medium (latent) | `internal/space/space.go:386-403` | `OpenFile` does not refuse `/.vault/…` | `reserved()` on reads |
| T1 | Medium | `ci.yml` | Real coverage invisible (integration artefact) | `-coverpkg` + threshold |
| P1 | Medium | `apps/web/src/views/DriveView.vue:819-867` | No virtualisation: one component per entry | Reuse `photoLayout` |
| C1 | Minor | `apps/web/src/views/DuplicatesView.vue:314` | `find()` in the template, N times per row | `computed` |
| C2 | Minor | `apps/web/src/components/Lightbox.vue:207-241` | Generation probes not cancelled on photo change (~2 min) | Increment `generation` per photo |
| C3 | Minor | `apps/web/src/views/DriveView.vue:330-351,519-567` | Bulk actions strictly sequential | Bounded concurrency |
| C4 | Minor | `apps/web/src/composables/useSpaces.ts:16`, `lib/imports.ts:206`, `lib/backup.ts:137` | Untranslated English strings | i18n keys |
| C5 | Minor | `apps/web/src/api/client.ts:1-2`, `api/types.ts:1` | Manual API types, drift undetected | Generate and diff in CI |
| C6 | Minor | `apps/server/internal/app/app.go:502-506` | No `IdleTimeout` | 120 s |
| S2 | Minor | `internal/space/space.go:406-425` | Windows reserved names accepted | List + trim dots/spaces |
| S3 | Minor | `internal/http/*decode*` | Raw JSON errors returned to the client | Stable code + detail in the log |
| F5 | Minor | `Lightbox.vue` 1,299 l., `DriveView.vue` 1,126 l. | Components too large to be safe | Gradual extraction |
| F6 | Minor | `apps/web/src/views/*` | No view tests for the most critical screens | Targeted view tests |
| P2 | Minor | `apps/web/src/views/DriveView.vue:169-192` | O(n) keyboard navigation with forced layout | Position cache |
| C7 | Nit | `internal/http/public.go:440`, `internal/media/service.go:557` | `time.After` in a (bounded) loop | `time.NewTimer` |
| L1 | Nit | `ci.yml` | `go` and `go-tools` run `go test ./...` twice | Merge |
| L2 | Nit | `.github/workflows` | Neither `golangci-lint` nor ESLint/Prettier | Eventually |

Note: the identifiers in this table are those of the original report; they differ from the section numbering in a few
places (for example the table's P1/P2, T1 and C1 do not match §5 and §7 one to one). The detailed findings in §3 to §7
are the reference.

---

## 10. Strengths to keep

1. **Consistent defence in depth**: authz by default, explicit CSRF, strict CSP, anti-SSRF on both network paths
   (import and update), path sanitisation with symbolic link resolution.
2. **Typed errors and context**: `domain.ErrInvalid/ErrNotFound/ErrConflict/ErrSuspended…` + `%w`, English and
   traceable interface messages, `request_id` propagated down to the logs.
3. **Storage discipline**: one write connection, WAL, bounded reader pool, write batches, embedded migrations, atomic
   writes (`.tmp` → `rename`), nothing written into the user's spaces.
4. **Deliberate frugality for the Pi 3**: `GOMAXPROCS` rather than `NumCPU`, `nice` on external tools, a single libvips
   thread per process, queue priorities, `content-visibility`.
5. **Product safeguards**: deletion ratio before purge (`scan.DefaultMaxRemovedRatio`), `MinGuardNodes`, filesystem
   change detection, trash and versions with scheduled purge, nothing is deleted without confirmation.
6. **Realistic integration tests** in `internal/app` (scans, imports, links, versions, concurrency, load) and useful
   front-end coverage (a11y, lightbox, pager).
7. **Careful operations**: privilege drop, replaceable binary with automatic rollback, read-only container, bounded
   graceful shutdown.

---

## Appendix — commands run

```
apps/server: go vet ./...              # OK
apps/server: go test ./...             # OK (internal/app ≈ 54 s)
apps/server: go test -cover ./...      # OK — see §7
apps/web:    bun run typecheck         # OK (0 errors)
apps/web:    bun run test              # 33 files, 426 tests OK
```

Routes/OpenAPI comparison (throwaway script, not versioned): 119 Go routes, 101 paths in the specification, only
expected gaps (`/` SPA and `/pub-static/public.css`).
