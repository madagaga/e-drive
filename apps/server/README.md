# e-drive server

Go server (stdlib `net/http`, modernc SQLite, goose, tusd), single binary with embedded front end.

```powershell
go build -ldflags "-X main.version=0.1.0" -o edrive.exe ./cmd/edrive   # build
go vet ./... ; go test ./...                                           # tests
$env:EDRIVE_STATE_DIR='.\tmp\state'; $env:EDRIVE_DATA_DIR='.\tmp\data'; go run ./cmd/edrive serve
```

Variables: `EDRIVE_STATE_DIR` (`/var/lib/edrive`), `EDRIVE_DATA_DIR` (`/data`), `EDRIVE_LISTEN` (`:8080`),
`EDRIVE_MAX_UPLOAD_SIZE` (bytes, default 20 GiB), `EDRIVE_MINISCAN` (`true`), `EDRIVE_SCAN_INTERVAL` (`24h`, `0` =
disabled; default of new spaces), `EDRIVE_SCAN_STABLE_AFTER` (`10s`, `0` = off); see "External changes" below. Authentication: `EDRIVE_TRUSTED_PROXIES` (empty), `EDRIVE_INSECURE_COOKIES` (`false`);
see "Authentication" below. Google Takeout import: `EDRIVE_IMPORT_DIR` (empty = no import folder), `EDRIVE_IMPORT_ALLOW_HTTP` (`false`), `EDRIVE_IMPORT_MAX_DOWNLOAD` (bytes, default 256 GiB); see "Google Takeout import" below. Android app served to phones: `EDRIVE_APP_DIR` (`/usr/share/edrive/app`: `e-drive.apk` and `app.json`; see `deploy/README.md`).
Cross-compilation: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/edrive`.

## Native storage (POC 1)

A space adopts an existing folder under `EDRIVE_DATA_DIR`; files stay real files with real names and nothing is
written in the folder except the user's own uploads. The SQLite index is a cache that can be rebuilt by scan.

State directory layout:

```
<state>/system.db            spaces registry (goose migrations)
<state>/spaces/<id>.db       per-space index (nodes), own goose migrations
<state>/tmp/uploads/         partial tus uploads
```

CLI (offline, no server needed; recreates and rebuilds a deleted `spaces/<id>.db`):

```
edrive spaces                              # list spaces
edrive scan <space>[:/path] [--recursive] [--force]   # scan a space or one folder of it
edrive scan --space <id|name> [--force]                  # whole space, recursive (same as `edrive scan <id|name>`)
```

`edrive scan hd1:/Documents/Factures` scans the direct entries of that folder, `--recursive` its whole subtree;
without a path the whole space is scanned recursively. `--force` confirms a mass disappearance, a changed filesystem
or an empty root.

A full scan that would purge more than 20 % of the known nodes (when there are at least 10) suspends
the space instead; `--force` (or `{"force": true}` on the API) confirms it.

API (see `../../api/openapi.yaml`): `GET /healthz`, `GET /api/version`, `POST|GET /api/spaces`,
`PATCH /api/spaces/{id}` (`scan_interval`), `GET /api/spaces/{id}/nodes`, `POST /api/spaces/{id}/scan`
(`{"path": "/Documents", "recursive": true}`; empty body = whole space), `GET /api/spaces/{id}/scan/status`,
`POST /api/spaces/{id}/folders`, `GET /api/spaces/{id}/files` (HTTP Range), tus uploads at `/api/uploads/`
(metadata `space_id`, `parent_path`, `filename`, optional `allow_case_collision`).

## External changes (POC 2)

On a native space the disk is the truth and the index only a cache. There is no watcher: changes made outside
e-drive are found by scans, which behave the same on local disks, SMB, NFS and sshfs.

- **Targeted scan**: API `POST /api/spaces/{id}/scan` with `path` and `recursive`, or `edrive scan hd1:/Docs`. A folder
  that vanished is reconciled through its nearest existing parent. A subtree scan never deletes anything (see
  "Tombstones") and never lifts a `suspended` status; only a forced scan of the whole space does.
- **Tombstones**: when a scan no longer sees an indexed entry it sets `missing_since` on the node instead of deleting it.
  Tombstoned nodes are hidden from listings, but a later scan that finds a new entry first matches it against the
  tombstones of the whole space (file id, then size + mtime + quick hash) and revives the node as a move: same uuid, new
  parent and name. So a file moved from folder A to B keeps its uuid whichever of A and B is opened or scanned first,
  as long as A is scanned before B (an entry found in B before A was ever rescanned is created as new). A tombstoned
  folder keeps its content attached (only the top-most node is marked) and brings it back when revived. Only a full
  recursive scan purges tombstones that are still found nowhere; the 20 % guard counts those purges, not the
  tombstoning.
- **Mini-scan on folder open**: `GET .../nodes?path=` first lists the folder on disk and reconciles its direct entries
  with the index (not recursive), then returns the listing with `refreshed` and `space_status`. Disable it with
  `EDRIVE_MINISCAN=false`. It never waits: when the space is offline or suspended, or a scan is running, the index is
  returned as it is.
- **Periodic scan**: an in-process scheduler (checked every minute, no cron library) fully scans each space whose
  `scan_interval` (default `EDRIVE_SCAN_INTERVAL`, changed with `PATCH /api/spaces/{id}`) has elapsed since its last
  scan or attempt. Due spaces are scanned one after the other; it stops with the server (an ongoing scan is canceled).
  Offline spaces are retried at each interval.
- **One scan per space at a time**: a per-space lock is shared by the API, the CLI of the same process, the scheduler
  and the mini-scan. A second scan does not wait: the API answers 409 `scan_running`, the scheduler and the mini-scan
  skip. The CLI is a separate process (offline) and does not share the lock with a running server.
- **Scan status**: `GET .../scan/status` (running, current path, `started_at`, last result and last error). Kept in
  memory only.
- **Renames and moves**: every node stores the file identity (`file_id`: Unix device + inode, Windows volume serial +
  file index). In a scan, a vanished node and an appeared entry with the same identity are a move: the node keeps its
  uuid, so albums, shares and favorites survive. Folders move with their content. For a file, the same size and mtime
  are required as well (guards against inode reuse). When the driver provides no identity (SMB, sshfs), files are
  matched by size + mtime + quick hash (xxh3 of the first and last 64 KiB + size); the hash of an indexed file is
  stored at indexing time (the old file is gone when the move is seen) and the hash of the new entry is computed only
  for candidates. Moves are not removals for the guard.
- **Files being written**: a file whose mtime is younger than `EDRIVE_SCAN_STABLE_AFTER` is skipped (`pending` in the
  stats) and picked up by a later scan; a known file keeps its previous index state meanwhile.
- **Absent mount**: the filesystem identity of the root (device id, volume serial) is stored on the space at creation
  (`fs_id`; a space without one records it at its first scan). Before every scan (mini-scan included) the root must be
  reachable, have the same identity and not be empty while the index is not; otherwise the space becomes `offline`,
  nothing is purged and the call fails with `ErrOffline` (HTTP 409, code `offline`). The next successful check sets it
  back to `active`. `force` accepts a new filesystem or an empty root. Nothing is ever written in the space. Device ids
  of network and FUSE mounts can change at each mount: such a space needs one forced scan after a remount.
- **Unicode and case**: names created through e-drive (uploads, new folders) are normalized to NFC. Names found on the
  disk are indexed exactly as they are. Creating a name that differs from an existing sibling only by case or
  normalization is refused with 409 `case_collision`, unless `allow_case_collision` is set (tus metadata or JSON field).

Writes of a scan are grouped in transactions of 500 operations. The file identity is read from the directory
listing when that is free (Unix inode) and, on Windows, only for new entries and for entries whose size or mtime changed.

Benchmarks (`go test -run xxx -bench . ./internal/app`): mini-scan of 1 000 files, full scan of 20 000 files in nested
folders (from scratch, and unchanged rescan).

## Media: metadata and thumbnails

Images and videos (judged by extension, see `domain.MediaTypeOf`) get a row in the per-space `media` table, kept in
step with the index after every scan and upload (`SyncMedia`; rows follow the node uuid, are reset when the size or
mtime of the file changes and dropped when the node is gone). A row with `thumb_status = pending` is a work item:
a small in-memory priority queue (on-demand request > added in the last hour > backfill) feeds a worker pool,
`max(1, NumCPU/2)` image workers plus one video worker, started with the server and stopped through the context.
Nothing runs under the space lock; each result is one short write.

- **Metadata** (pure Go, `internal/media`): EXIF/XMP through `github.com/evanoberholster/imagemeta` (MIT, see
  `docs/adr/0001-media-metadata.md`), sizes with `image.DecodeConfig` and a WebP header reader, MP4/MOV/3GP headers
  with a small box parser (`mvhd`, `tkhd`). Capture time: EXIF/QuickTime, else the file mtime. Width and height are the
  displayed ones (orientation applied).
- **Thumbnails**: `vipsthumbnail` (images) and `ffmpeg` then `vipsthumbnail` (video posters), run with a timeout
  (30 s image, 60 s video, killed on expiry), `nice -n 10` on Linux and a pixel limit of 200 MP. WebP, 400 px high,
  aspect ratio kept, never enlarged, EXIF orientation applied, sRGB, metadata stripped. Tools are detected at start-up
  (INFO with versions, WARN when missing: the files are then `unsupported`, and retried at the next start once the
  tools exist). The size is x400> (vips \"only shrink\"): a picture smaller than the target, or of unknown size, is never
  enlarged. HEIC/AVIF need libheif in libvips unless an embedded preview serves (below).
- **Embedded previews** (internal/media/preview.go, pure Go, bounded readers: every size, offset and count of the file
  is checked, reads are capped, candidates must start like a baseline/progressive JPEG): TIFF-based raw files (CR2, NEF,
  ARW, DNG, RW2, ORF, PEF: JPEGInterchangeFormat and compression 6/7 strips in IFD0, IFD1 and SubIFDs, the Panasonic
  JpgFromRaw tag) and CR3 always start from their embedded preview: the smallest one that is large enough for the size
  asked (400 px for the grid, 1920 for the large derivative), else the largest. HEIC/HEIF use a JPEG-coded item or the JPEG
  thumbnail of the Exif item for the grid when it is at least 400 px, otherwise libvips decodes the file (the large
  derivative always does); the largest embedded preview is the last resort when libvips cannot. (HEVC-coded 	hmb
  items cannot be decoded in pure Go and are ignored.) The orientation of the raw file is injected into the preview
  (previews rarely carry it). Rows made this way have thumb_preview = 1 (thumb_from_preview in the API) for a future
  \"regenerate in full quality\".
- **Live Photos**: a still (HEIC/JPG) and a video (MOV/MP4/M4V, at most 10 s) with the same base name in the same
  folder are paired (live_with on both rows) when each name has exactly one counterpart and, if both times come from
  the metadata, they are within 3 s (a whole-quarter-hour difference is tolerated: EXIF times have no zone, QuickTime
  ones are UTC). The pairing is re-evaluated each time a row is processed and repaired after each sync. The video is left
  out of the timeline; the still carries live_video.
- **Similar photos**: a 64-bit DCT pHash computed from the grid WebP (decoded with golang.org/x/image/webp, see
  docs/adr/0002-perceptual-hash.md) and stored in media.phash. GET /api/photos/{space}/{node}/similar finds the
  rows within a Hamming distance (default 6, at most 11) through four expression indexes on the 16-bit bands of the hash
  (pigeonhole with a probe radius of distance/4), then the exact distance in Go: no scan. Exact duplicates are L4.
- **Video codec**: the first sample entry of the first visual track (stsd) gives codec (avc1, hvc1, av01...); the
  client checks canPlayType before loading. On-the-fly transcoding is optional in the plan and is not implemented.
- Rows processed before this version are processed again once (migration 00012, lowest priority, cached thumbnails are
  reused) to fill the hash, the codec and the pairing.
- **Cache**: `<state>/cache/thumbs/<k[0:2]>/<k>-g.webp`, `k` = hash of size, mtime and the first and last 64 KiB of
  the file. Shared by all spaces, regenerable, never in a space.
- **API**: `GET /api/spaces/{id}/nodes/{nodeId}/thumb` (`200 image/webp` with a strong ETag, `202` + `Retry-After: 1`
  while it is generated, `404` `unsupported`/`thumb_failed`); folder listings carry a `media` object per image/video.
- Tests: the thumbnail flow runs against a fake thumbnailer; `TestToolsIntegration` and `TestToolsPreviewsIntegration`
  run the real tools when they are on the `PATH` (skipped otherwise; e.g. in an alpine container with
  `apk add vips-tools vips-heif ffmpeg`). `BenchmarkPhotos` (`internal/store/sqlite`) seeds 20,000 media rows.

## Documents: text extraction and content search

Documents are not rendered or previewed: their text is extracted for the search (and, later, the sorting rules).
`internal/doctext` keeps a per-space `node_text` table (migration 00013) keyed by node uuid like `media` (rows follow
renames and moves, are reset when the size or mtime changes, and are dropped by the next sync once the node is gone or
no longer has a text extension, which also covers files in the trash). A row with `status = pending` is a work item;
the status is then `done`, `empty` (nothing to index), `failed` (error kept in `error`) or `unsupported` (tool missing,
file beyond the limits, binary data). `SyncText` makes the new and changed files pending after each scan or upload
(through the same hook as the media sync) and every 5 minutes; a single worker extracts them one at a time, so the
extraction never takes more than one core and never delays the on-demand thumbnails.

| Source | Files | How | Limits |
|---|---|---|---|
| `pdf` | `.pdf` | `pdftotext` (poppler-utils) as a child process: `-l 20 -enc UTF-8`, text streamed from stdout, `nice -n 10` on Linux | first 20 pages, 200 MiB input, 30 s (killed), output capped (the process is killed when the cap is reached) |
| `office` | `.docx .xlsx .pptx .docm .xlsm .pptm .odt .ods .odp` | pure Go: `archive/zip` + `encoding/xml` streaming, only the parts that hold text (`word/document.xml`, `xl/sharedStrings.xml` + sheets' inline strings, `ppt/slides/slide*.xml`, ODF `content.xml`); visible text only (no formulas, numbers, comments, phonetic hints) | 100 MiB file, 5,000 entries (checked from the end-of-directory record before the directory is loaded; ZIP64 refused), 50 MiB read in all, 20 MiB per part, expansion ratio 100:1 per part (applied to the bytes really read, headers are not trusted), XML depth 100, 5 M tokens, entities never expanded, 60 s |
| `plain` | `.txt .md .markdown .csv .tsv .log .json .xml .html .htm .yaml .yml .ini .toml .srt .tex .rst .nfo` | first 1 MiB; UTF-8 (BOM stripped), UTF-16 LE/BE with BOM, otherwise UTF-8 when valid and Latin-1 when not; NUL bytes mean binary; tags, scripts, styles and comments are stripped from `.html/.htm/.xml` | 1 MiB read, 60 s |

All text is capped at 1 MiB and normalised: control and format characters are dropped (so the snippet markers can never
come from a document), runs of white space collapse. A limit hit after some text was found keeps that text (`done`);
a limit hit with no text, a corrupt file or a failing tool is `failed` (never retried until the file changes); a missing
`pdftotext` is `unsupported` with a `tool:` error, logged once at WARN at start-up, and those PDFs are retried at the
next start when the tool exists. Extractors never write to disk (a PDF on a driver without local files is copied to
`<state>/tmp/doctext` first, and removed) and a panic in one is recovered and recorded as `failed`.

- **Index**: `node_fts` is an FTS5 table with *external content* (`content = node_text`): the text is stored once, in
  `node_text`, and the index holds only the terms; `snippet()` reads the text from `node_text`. Contentless was not
  an option (no `snippet()`). Same tokenizer as the names (`unicode61 remove_diacritics 2`); only the 3-character
  prefix is indexed (`prefix = '3'`), as the 2-character prefix index would add about a third to the index for little
  gain. Triggers on `node_text` keep it in step; the sync upserts (never replaces) so that rowids are stable.
- **Search**: `GET /api/search` looks for the names first, then the text (`content=false` limits it to names): name
  hits, then content hits ordered by bm25; a node is listed once. Each item has `match` (`name`|`content`) and, for
  content hits, a `snippet` of about 14 words with the matches between U+0002 and U+0003 (clients escape it and turn
  the two markers into highlights). `kind=documents|images|videos|folders` filters by type (pictures and videos are
  matched by name only). Same query sanitising as the names.
- **Opening**: `GET .../files?inline=1` serves only an allow-list inline (PDF as `application/pdf`, with a CSP that only
  forbids framing, so that the native viewer works; pictures the browsers decode; audio; video; text formats as
  `text/plain; charset=utf-8`, html and xml included, so they are shown as source). SVG, Office files, archives and
  unknown types are always attachments. The Content-Type is fixed by the server, never sniffed.
- Tests: extractors on generated fixtures (docx/xlsx/pptx/odt built with `archive/zip`, a hand-made PDF) and hostile
  inputs (zip bomb, entity bomb, deep XML, huge sharedStrings, 5,000+ entries, forged entry count, binary, truncated or
  garbage files); the service and the search against a fake PDF extractor (`doctexttest.FakePDF`);
  `TestPdftotextReal` runs the real tool when it is on the `PATH` (skipped otherwise, e.g. in an alpine container with
  `apk add poppler-utils`). `BenchmarkTextSearch` (`internal/store/sqlite`) seeds 5,000 documents of about 20 KB.
  On a development machine (arm64, 12 cores) with 100 MB of text: the database file is 155 MB; a rare word is found in
  2 ms, a word present in every document in 240 ms, two common words in 580 ms, an absent word in 0.4 ms (50 hits each).

## Duplicates: exact copies and similar pictures

Package `internal/dedup`, decisions in [ADR 0003](../../docs/adr/0003-duplicate-detection.md). Nothing is ever
deleted or merged automatically: every decision is a button, and what is discarded goes to the trash.

- **Content hashes** (table `content_hashes` of each space database, keyed by node uuid with a size and mtime guard, so a
  changed file can never keep an old hash): the BLAKE3 hash (32 bytes) of every live file. Uploads (tus) hash the bytes
  while they arrive; the `internal/contenthash` worker hashes the rest in the background (files added or changed on disk,
  and the first pass over an existing library), one file at a time through a 128 KiB buffer, resting between files and
  giving way to the scan of the space. The same hashes answer `POST /api/uploads/check`. Files under 1 KiB never form
  groups (empty and tiny files are everywhere); until the worker is done the exact groups can be incomplete, which the
  summary reports as `hashing_pending`.
- **Groups** are derived data, computed in memory from the content hashes (exact: same size and same content hash, across all
  spaces) and from the perceptual hashes of the media rows (similar: Hamming distance up to 6 and aspect ratios within
  5 %, with the 16-bit bands of ADR 0002 kept in memory and union-find; pairs that are exact copies and the videos of Live
  Photos are not linked). A round runs 30 s after the last scan or mask/archive change (debounced) and every hour, and
  recomputes everything from the stored hashes: only the hashing is incremental. Group ids are stable (content
  hash, or digest of the members).
- **Decisions**: *keep these* trashes the others after re-reading them (the full hash must still be the group's; for a
  similar group the size and perceptual hash of the analysis) and after checking that a kept file still is what it was;
  the last copy can never be trashed, and read-only, offline or suspended spaces refuse. *Keep all, don't remind me*
  stores the member set in the system database (`duplicate_reviews`): the group stays hidden while its members are a
  subset of a review and comes back when a new file joins. *Hide* sets `masked_at` (gone from the drive listing, photos,
  search and favourites, still on disk); *Archive* sets `archived_at` (gone from the timeline, listed by
  `GET /api/photos?archived=1`). Both are index metadata like favourites, so they work on read-only spaces. The suggested
  original is the first of: in an album or a favourite, highest resolution, most complete metadata, oldest, shortest path.
- **API**: `GET /api/duplicates`, `/summary`, `POST /api/duplicates/{groupId}/keep|dismiss`, `POST
  /api/duplicates/apply-suggestions` (with `dry_run` for the preview), `POST /api/nodes/mask|unmask|archive|unarchive`,
  `GET /api/hidden`.
- **Numbers** (arm64 development machine): 100,000 files in two spaces (rows only) give 15,000 exact groups in 0.8 s and
  10,000 similar groups in 0.9 s, about 60 and 80 MiB allocated in total and 5 and 3 MiB retained
  (`TestDedupScale100kRows`, `internal/store/sqlite`); listing the files that still need a fingerprint over 100,000 rows
  takes 0.2 s. Tests: progressive hashing counts the bytes read through a counting driver, cross-space groups, tiny files,
  changed files, keep/refuse/verify, dismissal, masks and archive in every view, similar groups, read-only refusal, the
  HTTP endpoints.

## Authentication

Single-user instance: one account, a password plus a mandatory TOTP second factor. The server is meant to
sit behind a TLS reverse proxy (Caddy); HSTS is the proxy's job.

- **First run**: while no account exists, the server logs a one-time **setup token** at WARN
  (`first-run setup required ... setup_token=...`). It lives in memory only, is valid 24 h (or until used) and a
  restart generates a new one. Open `/setup` in the web interface, enter the token and a password
  (10 to 1024 characters), scan the TOTP QR code, enter the first code and save the 10 one-time recovery codes
  (shown once).
- **Login**: `POST /api/auth/login` with the password and either a TOTP code or a recovery code. Sessions are
  `edrive_session` cookies (HttpOnly, SameSite=Lax, Secure), sliding 30 days, 90 days at most. Argon2id
  parameters are calibrated at startup (about 0.5 s per hash, 19 to 32 MiB) and logged.
- **Account settings** (`/settings` in the web interface, `/api/account/*`): change the password (revokes every
  other session), regenerate the recovery codes, re-enrol the authenticator (the new secret only replaces the old
  one once a code from it is confirmed), list and revoke sessions. Each sensitive change re-authenticates with the
  current password plus a TOTP or recovery code, shares the login lockout, and is logged at INFO (failures at WARN).
  Session listings never contain tokens (the id is a SHA-256 of the token).
- **Deny by default**: every `/api/*` route (tus uploads included) needs a session, except `GET /api/version`,
  `GET /api/auth/me`, `POST /api/auth/login` and `POST /api/auth/setup/*`. `/healthz` and the web interface are public.
- **CSRF**: every `POST`/`PUT`/`PATCH`/`DELETE` to `/api` must carry `X-Requested-With: edrive` (tus clients too),
  and an `Origin` header, when present, must match the served host.
- **Brute force**: 5 failures in 15 min lock the client IP and the account for 1 min, doubling up to 1 h (`429` +
  `Retry-After`). State is in memory. Failed logins are logged at WARN with the client IP.
- **Behind a proxy**: set `EDRIVE_TRUSTED_PROXIES` (comma-separated CIDRs/IPs, default empty) to the proxy network.
  Only peers in that list may set the client address (last `X-Forwarded-For` hop) and the host
  (`X-Forwarded-Host`); otherwise the headers are ignored.
- **Local development over http**: `EDRIVE_INSECURE_COOKIES=true` drops the `Secure` cookie flag (a warning is
  logged). `scripts/dev.ps1` sets it.
- **Lost authenticator**: with shell access, `edrive auth reset --yes` deletes the account, the recovery codes and all
  sessions; the setup flow then runs again (a new token is logged when the front end next asks `/api/auth/me`).
- Responses carry `X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options: DENY` and a strict
  `Content-Security-Policy` (no inline scripts or styles: the front end must not need them).

Limitations (V1): the TOTP secret is stored unencrypted in `system.db`; the account-wide lock means someone
who knows the instance can keep the owner locked out by failing on purpose (the owner can wait or use the CLI).

## Public links (L5)

A link (`/api/links`, page "Shared links") exposes a file or a folder, read-only, to anyone who has its address
`https://<host>/p/<token>`. Package `internal/links` holds the rules, `internal/http/public.go` the visitor pages.

- **Token**: 192 random bits (32 base64url characters). Only its SHA-256 is stored (table `links`), so the address is
  shown **once**, at creation. Decision: no recoverable copy (an encrypted copy would put the key next to the database in
  the state directory and add nothing against a stolen backup); a lost address is replaced with `POST
  /api/links/{id}/token`, which kills the old one. The access log writes `/p/-` instead of the token.
- **Options**: expiry (mandatory, at most `EDRIVE_LINK_MAX_DAYS`, default 90, extendable by the owner), password
  (Argon2id, same parameters and concurrency bound as the account, 8 to 256 characters), download limit, view-only mode.
- **Binding**: a link points at `(space_id, node uuid)`, so it survives renames and moves. When the item is trashed or
  deleted the link no longer resolves (status `broken`); restoring the item from the trash gives it back its uuid, so the
  link works again. Revoke it to end it for good.
- **Visitors**: no account, no session cookie. The pages are rendered by the server (`html/template`, one embedded
  stylesheet, no script, no inline style: the strict CSP applies unchanged). A correct password sets `edrive_link`, an
  HMAC-signed grant valid 2 h, bound to the link id, its token hash and its password hash, scoped to `Path=/p/<token>`,
  `HttpOnly; SameSite=Lax; Secure` (not `Secure` with `EDRIVE_INSECURE_COOKIES`). The signing key is in memory:
  a restart asks for the password again.
- **Folder links** only descend through the children of the shared folder: the relative path is validated (`..`, `.`,
  empty segments, backslashes, NUL and reserved names are refused) and then resolved one child at a time in the index.
  Nothing above the folder is listed or reachable.
- **Downloads**: counted in one SQL statement (`UPDATE ... WHERE downloads < max_downloads`) on the single write
  connection, so concurrent requests cannot exceed the limit. Every attachment `GET` counts, range requests included
  (a range must not be a way around the limit); `HEAD` and inline views do not. `Range` is supported.
- **Previews**: pictures and videos go through the thumbnail service (WebP, re-encoded **without EXIF or GPS**).
  Originals are served as they are. A view-only link serves pictures only as derivatives; video, audio, PDF and text
  are streamed inline from the original, which a determined visitor can still save: view-only is a convenience, not DRM.
- **No information leak**: unknown, malformed, expired, revoked, exhausted and trashed links return the same 404 page.
- **Brute force**: wrong passwords are limited per link and client address (5 in 15 min, then 1 min doubling to 1 h) and,
  more loosely, per link overall (40), in addition to the semaphore that bounds concurrent hashes.
- Responses carry `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex, nofollow, noarchive`, `Cache-Control: no-store`.

## Audit log (L5)

`audit_log` in `system.db`, append-only through the application, read with `GET /api/audit` (filters `action` exact or
prefix ending in `.`, `actor`, `since`, `until`; paging with `before`/`next_before`) and shown on the "Activity" page.

- Recorded: `auth.login` (also failures, actor `anonymous`), `auth.setup_start`, `auth.setup`, `auth.logout`,
  `account.*` (password, recovery codes, authenticator), `session.revoke`, `session.revoke_others`, `space.create`,
  `space.settings`, `trash.move`, `trash.restore`, `trash.purge`, `trash.empty`, `version.restore`, `version.delete`,
  `link.create`, `link.update`, `link.rotate`, `link.revoke`, and for visitors (actor `link:<id>`, address truncated to
  /24 or /48) `link.access`, `link.unlock`, `link.password_failure`, `link.download`.
- The owner operations are recorded by a middleware keyed on the route pattern (`auditRoutes` in `internal/http/audit.go`);
  request bodies are never read. Details are scrubbed of keys that look like secrets, so no password, token or code is
  written. A write failure is logged and never fails the request.
- Retention: `EDRIVE_AUDIT_RETENTION` (default `8760h`, `0` keeps everything), purged hourly together with expired
  sessions and links revoked or expired more than 90 days ago.

Security controls and their verification: [`docs/security-checklist.md`](../../docs/security-checklist.md). Variables:
`EDRIVE_LINK_MAX_DAYS` (90), `EDRIVE_AUDIT_RETENTION` (`8760h`).

## Google Takeout import (L6)

Package `internal/importer`, API `/api/imports` (see `api/openapi.yaml`), UI Settings → Import, user guide in
`deploy/README.md` section 9.

- **Sources** are `ArchiveSource`s (`source.go`): the import folder / data folder (`folderSource`) and public https
  addresses (`urlSource` + `Downloader`). Google Drive over OAuth (mode A) is the missing third one: it would be
  registered under `domain.ImportModeDrive`; the API and the UI already refuse it with a clear message.
- **Archives** (`archive.go`) are read without extraction: `archive/zip` over a `ReaderAt`, `tar`+`gzip` streams, or a
  directory tree. Every entry path is validated (`CleanEntryPath`: no `..`, absolute, NUL), links and devices are
  skipped, and `Limits` stop a bomb (entry count, total and per-entry size, compression ratio, a lying header).
- **Two passes.** Pass 1 reads every archive: counts, the unsupported entries, and the JSON sidecars into an in-memory
  index per folder (sidecars may sit in another part than their photo). Pass 2 imports. `sidecar.go` matches the names
  Takeout produces (`<title>.json`, `<title>.supplemental-metadata.json`, both cut to 51 characters, `(n)` counters,
  `-edited` pictures, and the title stored in the JSON as a fallback).
- **Writes** only go through `space.Service` (`app/import_adapter.go`): `Mkdir` and `Ingest` (which now takes an optional
  `ModTime`). The entry is staged in `<state>/tmp/import/<job>/` while it is hashed (BLAKE3), compared with the files of
  the same size of the space (`FilesOfSize` + `dedup.ContentHash`) and with what the job already imported, then moved.
- **Sidecars** are stored in the space database (`media_sidecar`, space migration 15) and applied to the media row in the
  same transaction as the metadata of the file (`UpdateMedia`, `SetSidecar`): capture time EXIF > sidecar > file time >
  index time (`taken_source` gains `sidecar`, space migration 16 rebuilds the `media` table for its CHECK), position when
  the file has none. The description is stored too (not shown yet).
- **Jobs** (`import_jobs`, `import_entries`, `import_albums`, system migration 24): one at a time, started in the
  background. Each imported or duplicate entry is recorded as it is done; a restart marks running jobs `interrupted`;
  *resume* skips recorded entries (failed ones are tried again). The entries of a finished job are deleted once its
  report is stored.
- **SSRF** (`netguard.go`): a `DialContext` that resolves the host, refuses the whole name if one address is not public
  (`PublicOnly`), and dials the address it checked; no proxy; redirections are limited and re-checked by the dialer.
