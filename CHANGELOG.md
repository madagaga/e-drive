# Changelog

All notable changes to e-drive are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2027-01-01

Pull the new image (`docker compose pull && docker compose up -d`): it brings the server, the app and the security fixes
of the system below it. The binary-only update from Settings > System gives the server only.

The database does not change: to go back to 0.5.0, run its image again.

### Added

- Android app: **Sort one by one**, from To sort. Each entry is shown large, with the suggested folder: accept it, choose
  another one, leave the file there or delete it. The last decision can be undone. It needs an instance of this version.

### Changed

- A paired phone may now sort what waits in the receiving folder: file it, leave it, move it to the trash, and undo that.
  It still cannot move or delete anything else, overwrite a file or empty the trash.
- Android app: once a day, the backup asks the instance about the files already sent. Those you deleted there are shown as
  deleted rather than backed up, and are not sent again; a restored file counts as backed up again.
- The page of a public link is in French or in English, as the browser of the visitor asks.
- The result of the test of a backup destination is translated.

### Security

- The Docker image is based on Alpine 3.25, which gets security fixes until November 2028: 3.20 no longer did. It brings
  newer versions of the tools for the previews (ffmpeg 9.1, libvips 8.19), the text of PDF files and the backups.
- A release image is scanned for known vulnerabilities, for both architectures, before it is published under its version
  and `latest`.

## [0.5.0] - 2026-12-31

Pull the new image (`docker compose pull && docker compose up -d`) to get the server and the app. The binary-only update
from Settings > System is enough for the server, but keeps offering the older app, which may send deleted files again.

The database gains a small table. To go back to 0.4.2, restore the database copy taken before the update (see
`docs/upgrading.md`).

### Added

- "To sort" can be filtered: the search box looks in the names and the suggested folders, and two menus choose the type
  of file and whether there is a suggestion. The buttons then only act on the items shown.
- "To sort" can delete an item, or all the items shown by a filter. They go to the trash.
- "Sort one by one" in "To sort": each item in large, with what to do with it (accept, another folder, leave, delete,
  skip, undo), also with the keyboard.
- The phone backup does not send a file you deleted in e-drive again, even after the app was installed again, from
  another phone or once the trash is empty: the server remembers the hash of the deleted files. The app shows it as
  deleted on the instance. Restoring the file, or sending it on purpose, makes the server forget. This needs the new
  app, and does not cover the files deleted before this version.

### Changed

- Fewer notifications: a series of accepted, deleted or dismissed items is one notification, which undoes them all, and
  at most three are shown at the same time.

### Fixed

- Editing a sorting rule that uses a regular expression removed the date part of its folder (`<year>/<month>`...). Saving
  it then sent the files to the wrong folder, or to the root of the space. Check the folder of the rules you edited with
  0.4.2.

## [0.4.2] - 2026-12-31

Pull the new image (`docker compose pull && docker compose up -d`) to get the server and the app. The binary-only update
from Settings > System is enough for the server, but keeps offering the older app.

The first start builds a search index of the names, which can take a moment on a large library. To go back to 0.4.1,
restore the database copy taken before the update (see `docs/upgrading.md`).

### Added

- Android app: the backup also takes other folders of the phone, such as Downloads or the documents of WhatsApp, with
  every kind of file. Add them in the backup settings, each with its own destination if you want. Subfolders are kept.
  Android asks for the access to all files when you add the first one; the app reads the folders you add and nothing
  else, and never changes or deletes a file on the phone.
- "To sort" has sorting rules (button Rules). A rule takes some files, by kind and by a text of their name, or with a
  regular expression, and suggests a folder made from their date: `Photos/<year>/<year>-<month>-<day>`. The named groups
  of an expression can be used in the folder: `^Bill_(?<client>[^_]+)_(?<year>\d{4})` with `Bills/<client>/<year>`. The
  form shows where the files waiting would go before you save.
- Rules only suggest: nothing moves until you accept, and the missing folders are created then. When no rule fits, the
  suggestions made from your past moves and the names of your folders are still there.
- "To sort" shows a thumbnail of the photos and videos, and a larger one next to the reason of the suggestion.

### Changed

- The search finds a text anywhere in a name, not only at the beginning of a word: `20260715` finds
  `IMG20260715.jpg`, `annual` finds `MyAnnualReport.pdf`. It needs three characters or more, and these results come
  after the others. The search in Photos does the same.
- Accepting all the suggestions is now one background task when there are more than 30, or when files go to another
  space. It goes on when you close the page.
- The Duplicates page fills up while the files are being analysed, without reloading it, and says that the analysis is
  still running. Your selection is kept.

### Fixed

- Thumbnails could vanish when a list was refreshed.
- On a phone, "To sort" did not show the suggested destination.

## [0.4.1] - 2026-12-29

Pull the new image (`docker compose pull && docker compose up -d`) to get the server and the app. The binary-only update
from Settings > System is enough to pair a phone, but keeps offering the 0.4.0 app.

### Added

- The photo backup of the Android app can send files to "To sort": as the default destination, or for one folder of the
  phone only. If "To sort" is off on the instance, the files wait and the app says why.

### Fixed

- Pairing a phone failed with "The instance answered something unexpected" when e-drive is behind an https reverse proxy
  that is not listed in `EDRIVE_TRUSTED_PROXIES`, as in the default Compose file. The QR code carried an `http` address,
  which the proxy redirects. It now carries the address of your browser, and the app switches to `https` when the
  instance redirects to it.
- In the same case, the address of a new public link started with `http` instead of `https`.
- Moving a big file to the trash could take twice as long as before while the server was computing the content hashes of
  your files, which it does for the whole library after the update to 0.4.0. That work now pauses, even in the middle
  of a file, while you move, delete or restore something.

## [0.4.0] - 2026-12-29

**Pull the new image** (`docker compose pull && docker compose up -d`): it carries the Android app. The binary-only
update from Settings > System works too, but the instance then has no app to offer.

After the update, the server reads every file once in the background, at low priority, to compute the hash used by
Duplicates and by the phone backup. This can take hours on a large library; the list of duplicates fills up as it goes.
Your past decisions on duplicates are kept. To go back to 0.3.x, restore the database copy taken before the update
(see `docs/upgrading.md`).

### Android app

- New app for Android 8 and later, in English and French. Your instance offers it on its `/install` page: open the QR
  code in Settings > Sessions & devices > Install the Android app. Later versions are offered by the app itself and
  downloaded from your instance.
- Pair a phone by scanning a QR code, with nothing to type, and approve it in the browser. Settings > Sessions & devices
  lists the paired phones and revokes them.
- Photo and video backup in the background, folder by folder, each with its own destination if you want one. It uses
  Wi-Fi only by default, can wait for the charger, resumes after an interruption and does not send again what the
  instance already has.
- Browse the files and photos, search, open pictures and videos, and download files to the phone.
- Send files from any app with the Android share menu, to To sort or to the folder you choose.
- Optional lock with the fingerprint, the face or the screen lock of the phone.
- A paired phone can browse, download and add files. It cannot delete files or change the settings of the instance.

### Duplicates

- Exact duplicates now come from the hash of the whole content of every file.

### API

- New endpoints for the app: device pairing and paired devices, `POST /api/uploads/check`, browsing by kind and recent
  files, `GET /api/app/android` and the APK. Paired phones authenticate with a bearer token limited to the operations
  they need.
- Spaces now include `capacity` (total and free bytes).
- In the summary of the duplicates, `pending_fingerprints` is replaced by `hashing_pending`.

## [0.3.0] - 2026-12-16

Can be installed from Settings > System as a binary-only update when you run the 0.2.1 image. The database gains a
table for background tasks: to go back to 0.2.x, restore the database copy taken before the update (see
`docs/upgrading.md`).

### Activity

- Long actions run as background tasks: applying the duplicate suggestions, and restoring, deleting or emptying many
  trash items at once. An Activity panel next to the uploads shows their progress, lets you cancel them, and offers
  Undo when they are done. You can leave the page while they run.
- A task that a restart interrupts is marked as interrupted; what it already moved stays in the trash.

### Search

- The search box follows the page you are on: the current folder and its subfolders in the Drive (with a button to
  search all spaces), pictures and videos in Photos, the Trash, and the lists of Favourites, Shared links, Duplicates
  and Albums. The search is kept in the address, so reloading or going back keeps it.

### To sort

- Upload files and folders straight into To sort, with buttons or by dropping them on the page.

### Performance

- Moving files to the trash, or between spaces, when they are on another disk than e-drive's data copies them in
  large blocks (about 5 times faster), and lets the kernel copy them when both are on the same disk.

### API

- `POST /api/duplicates/apply-suggestions` (except `dry_run`) and `POST /api/trash/restore`, `/purge` and `/empty`
  now start a background task and answer `202` with it. Follow it with `GET /api/jobs/{id}`.

## [0.2.1] - 2026-12-15

**Pull the new image** (`docker compose pull && docker compose up -d`): this release fixes the image itself, so it is
not offered as a binary-only update.

### Fixed

- Binary updates from Settings left the container restarting in a loop (`chown: /var/lib/edrive/bin: Permission
  denied`) with the hardened Compose file. If your instance is stuck that way, run once
  `docker compose run --rm --no-deps --user 1000:1000 --entrypoint sh app -c 'rm -f /var/lib/edrive/bin/edrive*'`
  (your `PUID:PGID` if you changed them), then pull this image.

### Trash

- One Trash for all spaces: items from every space are listed together, with the space they come from and a space
  filter. Select several items to restore or delete them forever, and empty the trash of every space or of one.
- Undo after sending files to the trash (Duplicates, Drive, Photos) restores them in one request.

### Duplicates

- Uncheck every copy of a group to send the whole group to the trash; a confirmation always says that no copy is kept.

## [0.2.0] - 2026-12-15

Can be installed from Settings > System as a binary-only update: the Docker image of 0.1.0 is still enough.

### Drive

- Upload a whole folder, from the New menu or by dropping it on the Drive; its subfolders are recreated, and a folder
  that already exists is merged into.
- Hide or unhide files and folders from the Drive menu. Hiding a folder hides everything in it from the Drive, Photos
  and search; nothing changes on the disk.
- Files and folders whose name starts with a dot are hidden by default.
- A "Show hidden items" toggle in the Drive toolbar shows them, dimmed and marked "Hidden".
- "Cancel all" in the uploads panel.

### Import

- Upload an archive from your computer in the Import wizard (for example a Google Takeout). It is read directly, without
  being unpacked to disk, and deleted when the import ends. An archive uploaded in the Drive stays a plain file.
- Archives in `.tar`, `.tar.gz`/`.tgz` and `.tar.bz2` are now supported, besides `.zip`, wherever an archive is
  accepted. `.tar.xz` and `.tar.zst` are refused with a clear message.
- A plain `.tar` in the import folder is now opened as an archive instead of being imported as one file.

### Settings

- Remove a space whose folder is no longer mounted. Only what e-drive knows about it is removed (index, favourites,
  album entries, share links); the files themselves are never touched.

## [0.1.0] - 2026-12-15

First release. e-drive is a self-hosted alternative to Google Drive and Google Photos for one person, shipped as a
Docker image (`ghcr.io/madagaga/e-drive`, linux/amd64 and linux/arm64) and as a single server binary.

### Drive

- Browse the folders you mount under `/data/<name>` as spaces; your files stay plain files and e-drive writes nothing in
  them.
- Resumable uploads, rename, move, trash, restore, file versions and favourites.
- All spaces can be shown together in one combined Drive root.
- Move files and folders from one space to another; they keep their identity (links, albums, favourites).
- Archive and hide items; both lists live in a Settings tab.
- Large folders stay fast: the grid and the list only render what is on screen, and archive, activity and notification
  lists load as you scroll.
- Storage usage is computed from the space indexes instead of the disk fill.

### Photos and albums

- Timeline by date with a lightbox, previews of HEIC and RAW pictures, Live Photos and videos.
- Filters on the timeline (including by camera) and exclusions to keep chosen folders out of Photos.
- Albums, and a virtual album can be applied as a real folder (and undone).
- Archive from the selection bar and the lightbox.
- Thumbnail cache usage and a cleanup action in Settings.

### Duplicates

- Finds exact copies and visually similar pictures, with a suggested copy to keep in each group.
- Adjustable similarity threshold; similar groups are recomputed when it changes.
- Nothing is deleted without confirmation, and large or similar-picture trash actions ask for an extra confirmation.
- New duplicate groups are announced in the notification bell.

### To sort (receiving folder)

- Optional receiving folder that collects uploads (for example from a phone), with a first-run set-up screen.
- A To sort inbox with a suggested destination for each item, accept-all, and undo for moves within a space.
- Uploads can be routed to the receiving folder.

### Sharing links

- Public links to a file or a folder, with expiry, password and download limit, and view-only links.
- Folder links are confined to the shared folder.
- Activity log for public links.

### Federation between e-drives

- Share a folder or a disk with another e-drive instance; the shared disk appears like a space on the recipient's side.
- The recipient can browse, view and download, and copy files into a local space.
- Shares can be revoked at any time; ended shares can be removed from the history.
- Requests between instances are signed; copy jobs survive a restart.
- Sharing over plain http on a private network is possible with `EDRIVE_FEDERATION_ALLOW_HTTP`.

### Import

- Import wizard with a dry run first: from a public link, from the import folder, or from a USB drive plugged into the
  server (see the deployment guide).
- Google Takeout (Photos and Drive) keeps dates, places and albums; duplicates are skipped.
- Folders are imported with their structure, with a preview of the folders that will be created.

### Backup

- Nightly consistent copies of all databases, with a "Copy now" button; the last 7 are kept by default.
- Optional rsync backup in dated snapshots to another disk or machine, with a restore of a file or folder from the UI.
- `edrive restore` command to bring a database back from a copy.

### Search

- Search by name and inside documents (PDF, Office, text) with full-text search.

### Settings and admin

- First-run setup wizard: account, spaces, basics and next steps.
- Single account with mandatory two-factor authentication (TOTP) and recovery codes.
- Notification bell for backup failures, available updates and new duplicate groups.
- Audit log, session list and password change.
- Sign-in works with password managers and one-time-code autofill.
- Settings > System > About lists the third-party licences.

### Updates

- Settings > System > Updates reports the server binary, the Docker image and the mobile app channels.
- One-click update of the server binary from GitHub releases (checksum verified), with an automatic fallback to the
  image binary after three failed starts, and a button to go back to the image binary.
- The daily update check can be turned off (`EDRIVE_UPDATE_CHECK=false` or the setting).
- Each release publishes `edrive-linux-arm64`, `edrive-linux-amd64`, `release.json`, SPDX SBOMs and the third-party
  notices.

See [docs/upgrading.md](docs/upgrading.md).

### Security

- Hardened server: idle timeouts, safe access log flushing, reserved `.vault` folder protected from reads, Windows file
  names handled.
- Built with Go 1.26.12 for the `net/http` security fixes; the image upgrades Alpine packages (musl CVE fix).
- Security checklist with the tests and manual steps for each control: [docs/security-checklist.md](docs/security-checklist.md).
- Free software under AGPL-3.0 with all third-party licences listed.

### Accessibility and languages

- Web interface in English and French, switchable in the settings.
- Many server messages (notifications, alerts, API errors, import reports) are translated through codes and parameters.
- Audited against WCAG 2.2 AA with automated axe and contrast checks; see [docs/accessibility.md](docs/accessibility.md).

### Performance

- The embedded web UI is served with cache headers and ETag revalidation.
- Thumbnails of duplicate groups are precomputed, stale lightbox requests are aborted and batch actions have bounded
  concurrency.
- Designed for small machines; tested under Docker with `--cpus=1 --memory=1g`.

### API

- The HTTP API is described by a hand-written OpenAPI file, `api/openapi.yaml`; the web types are generated from it and
  checked in CI.

### Known limitations

- There is no mobile app yet; an Android app is planned.
- e-drive has not been validated on real Raspberry Pi hardware; it was tested under Docker with
  `--cpus=1 --memory=1g`.
- Some server texts that include a low-level error message (for example a failed move or an archive that could not be
  deleted) stay in English in the French interface.
- When the two halves of a Live Photo are moved to different spaces, they lose their link.
