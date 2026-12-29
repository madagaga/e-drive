# Deploying e-drive

e-drive ships as one Docker Compose project: `caddy` (HTTPS) and `app`.
Requirements: a Linux machine (amd64 or arm64) with Docker and the Compose plugin.

> e-drive is still under development. Start with a test disk or a copy of your
> data: trash and rename move real files.

## 1. Get the image

CI publishes a multi-architecture image (linux/amd64 and linux/arm64) to
`ghcr.io/madagaga/e-drive`: `latest` follows the newest release tag (`vX.Y.Z`),
`edge` follows `main`. `docker-compose.yml` uses `latest`. Get the compose files
(clone the repository, or copy the `deploy/` folder), then:

```sh
cd e-drive/deploy
cp .env.example .env        # then edit it (see below)
docker compose pull app
```

To build the image on the target machine instead (for example from your own
changes): `docker compose build app`.

## 2. Configure `.env` and your disks

- `EDRIVE_DOMAIN`: the public name of the instance (its DNS must point to the Caddy machine).
- `PUID` / `PGID`: owner of the files on your disks (`id -u`, `id -g`). The app
  reads and writes as this user. Any numeric uid/gid works, including ones with
  no account in the image: the container adds the entries it needs at each start.
- Disks: in `docker-compose.yml`, add one volume per disk under `app.volumes`,
  each mounted at `/data/<name>`:

  ```yaml
      - /mnt/hd1/data:/data/hd1
  ```

  Every folder under `/data` shows up in the web UI when you add a space.

## 3. Choose where Caddy runs

### Side by side (default)

Caddy and the app run on this machine; ports 80 and 443 must be reachable from
the Internet for the Let's Encrypt certificate.

```sh
docker compose up -d
```

### Remote Caddy (over a VPN)

Caddy runs on another machine (e.g. a VPS) linked to this one by a VPN
(WireGuard, Tailscale…). TLS ends on the remote machine, so only use this mode
if you trust it (TLS passthrough, where the remote machine only forwards the still-encrypted stream, is the safer alternative).

On the e-drive machine:

1. In `.env`, set `EDRIVE_BIND` to this machine's VPN address (e.g. `10.8.0.2`)
   and `EDRIVE_TRUSTED_PROXIES` to the Caddy machine's VPN address (e.g. `10.8.0.1/32`).
2. In `docker-compose.yml`, uncomment the `ports:` block of the `app` service.
   The port is published on the VPN address only.
3. Start the app alone:

   ```sh
   docker compose up -d app
   ```

On the Caddy machine, add a site to its Caddyfile:

```caddyfile
drive.example.com {
	encode zstd gzip
	header {
		Strict-Transport-Security "max-age=31536000; includeSubDomains"
		Permissions-Policy "camera=(), microphone=(), geolocation=()"
		-Server
	}
	reverse_proxy 10.8.0.2:8080 {
		# Large uploads go through tus in chunks; keep slow links alive.
		transport http {
			read_timeout 10m
			write_timeout 10m
		}
	}
}
```

Keep the `Host` header untouched (Caddy's default): the app checks that the
browser's `Origin` matches it.

Check from the Caddy machine: `curl http://10.8.0.2:8080/healthz` must answer `{"status":"ok"}`.

## 4. First start

1. Read the one-time setup token in the logs:

   ```sh
   docker compose logs app | grep setup_token
   ```

   It is valid 24 h and lives in memory: a restart prints a new one.

2. Open `https://<EDRIVE_DOMAIN>`, enter the token, choose a password, scan the
   TOTP QR code with an authenticator app and **store the recovery codes**.
3. Add a space: pick one of the folders mounted under `/data`.

Locked out (lost TOTP and recovery codes)? Reset the account (your files and spaces
are kept); a new setup token is printed in the logs when you next open the web UI:

```sh
docker compose exec app edrive auth reset --yes
```

## 5. Back up

Your files stay plain files on your disks, readable without e-drive. What only
e-drive knows (accounts, sharing links, albums, favourites, trash, versions,
indexes) lives in its state volume (`edrive_state`). Keep **three copies on two
kinds of storage, one of them elsewhere**. A RAID or a mirror is not a backup:
a deleted file, a corrupted one or ransomware is copied to every disk at once.

### What e-drive does by itself

Every night (02:00 server time, and on "Copy now" in **Settings > Backup**)
e-drive writes a consistent copy of `system.db` and of every space database to
`<state>/backups/db/<timestamp>/` (SQLite `VACUUM INTO`: safe while the server
writes). The last 7 copies are kept (changeable). Copying a live SQLite file by
hand is not safe; use these copies. This happens even when the integrated backup
below is off. A failed copy raises an alert.

### Integrated backup (optional, off by default)

**Settings > Backup > Backup to another disk or machine** runs `rsync` into dated
snapshots (`<destination>/edrive-<id>/snapshots/YYYY-MM-DDTHHMMSS/`). Each
snapshot looks like a full copy, but unchanged files are hard links, so they
take no extra room. A snapshot holds a fresh copy of the databases, the state
folder (without thumbnails, temporary files and the SSH key) and the spaces you
select. It runs every day at the hour you choose, and on "Back up now". Old
snapshots are removed only after a run succeeded (default: 7 daily, 4 weekly and
6 monthly). A failed backup, or none for 48 hours, raises an alert in the
sidebar and on the Security page. The official image includes `rsync` and
`openssh-client`.

**To a disk or share mounted on the server** (a second disk, NFS, SMB mounted by
the host): add a volume to the `app` service, writable by `PUID:PGID`, for example

```yaml
      - /mnt/backup-disk:/backup
```

recreate the container, then in Settings > Backup choose "A disk or share mounted
on this machine", folder `/backup`, press "Test connection", and turn the backup
on. The destination must be another disk than your spaces and the state volume.

**To another machine over SSH**: on the machine, create a user and a folder it
can write to (for example `/srv/e-drive-backup`, absolute, no spaces). In
Settings > Backup choose "Another machine over SSH", enter the machine, port,
user and folder, and press "Generate key". Add the shown public key to
`~/.ssh/authorized_keys` of that user, then press "Test connection": e-drive
shows the **fingerprint of the machine**. Compare it with
`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on the machine and accept it.
From then on e-drive always runs `ssh` with `StrictHostKeyChecking=yes`, only
with its own key and with no password prompt; if the key of the machine changes
the backup stops until you accept the new fingerprint. `rsync` must be installed
on the remote machine too. Any `PUID`/`PGID` works: the container adds the
passwd entry ssh needs at each start (in `/tmp`, the root filesystem stays
read-only).

Copies are **not encrypted**. Backing up to a machine you do not fully control
(a friend's server, cloud storage) is better done on the host with an encrypted
tool (below).

### Restore

- **A file or a folder**: Settings > Backup > Snapshots > Browse a snapshot,
  open the space, press "Restore" next to the item. It is copied into a new
  folder `Restored <date>` at the root of the space, through the normal write
  path (the index stays consistent); nothing is overwritten. The space must be
  writable.
- **A database** (lost or damaged state): stop the app, then

  ```sh
  docker compose stop app
  docker compose run --rm app edrive restore list
  docker compose run --rm app edrive restore system <copy> --yes
  docker compose run --rm app edrive restore space <space-id> <copy> --yes
  docker compose up -d app
  ```

  `<copy>` is a name shown by `list` (for example `2026-12-08T020000Z`). The copy
  is checked with `PRAGMA integrity_check` first, and the file it replaces is kept
  as `<name>.before-restore`. The command refuses to run while the server has the
  database open. After restoring a space database run
  `docker compose exec app edrive scan <space> --force` to bring its index up to date
  with the files on disk. If the whole state volume is lost, copy a snapshot's
  `db/` and `state/` folders back into a new volume, then restore as above.
- **Everything**: copy the wanted snapshot back with `rsync -a` (it is a plain
  folder tree), spaces from `spaces/<space-id>/`.

### Host-side alternative

You are free to ignore the integrated backup and back up from the host with your
own tool: `restic` or `borg` (encrypted, deduplicated, to a USB disk or remote
storage), ZFS/Btrfs snapshots, or a plain `rsync` cron. Back up the spaces (your
folders under `/data`), **and the state volume, preferably its `backups/db/`
folder** (the consistent copies) rather than the live `*.db` files. Also keep the
key of any encryption you add somewhere else: without it the backup cannot be
restored.

### Test your restore

A backup you never restored is a hope. Once after the setup, then now and then
(monthly is a good rhythm): restore one file from the latest snapshot in the UI and
open it, and try `edrive restore list` on a copy of the state. Time it: you will
want to know how long a real recovery takes before you need it.

## 6. Update

With the published image:

```sh
docker compose pull app
docker compose up -d app
```

If you build the image yourself: `git pull` (or copy the new sources), then
`docker compose build app && docker compose up -d app`.

### Updates: three channels

A release (`vX.Y.Z`) updates three things, each in its own way. **Settings > System > Updates** shows the state of each.

| Channel | What | How |
| --- | --- | --- |
| Binary | the `edrive` server program | one click in Settings > System > Updates ("Update the binary") |
| Image | the OS layer, helper tools (ffmpeg, vips...) and the entrypoint | `docker compose pull && docker compose up -d` |
| Mobile app | the Android app | the instance offers it (see "Android app" below); the app proposes the update |

**Binary-only update.** The server asks GitHub (once a day, and when you press "Check now") for the latest release of
`madagaga/e-drive`: only that request is sent, over https. When a newer version exists and the image is recent
enough (`min_image` of the release, see `deploy/min-image-version`), "Update the binary" downloads
`edrive-linux-<arch>` to `bin/edrive.new` in the state volume, checks its sha256 against `release.json`, runs it once
to check its version, moves it to `bin/edrive` and restarts. The container restart policy (`restart: unless-stopped`)
brings it back, and the entrypoint runs the binary of the state volume instead of the one of the image **as long as it
is newer than the image**: after `docker compose pull` brings an image with the same or a newer version, the stored
binary is ignored and removed. If the release needs a newer image, the page says "Image update required" and nothing is
installed. It only works from the published image (not for a local build, and not on another platform than
linux/arm64 or linux/amd64).

**If the new binary does not start.** The entrypoint counts the starts of `edrive serve` in `bin/failures` and the server
deletes that file after a minute of healthy running. After three starts that never got there, the image binary runs
again, the file `bin/reverted` is left, and the page and the alerts say so. The updated binary is tried again only after
a new update.

**Going back by hand.** "Back to the image's binary" removes `bin/edrive*` and restarts. Without the page:
`docker compose run --rm --no-deps --user 1000:1000 --entrypoint sh app -c 'rm -f /var/lib/edrive/bin/edrive*'`
(your `PUID:PGID` if you changed them) then `docker compose restart app`. This works even when the app container keeps
restarting.

**Turning the check off.** Set `EDRIVE_UPDATE_CHECK=false` in `.env` (it locks the setting), or switch off "Check for
updates" in Settings > Parameters. The server then never contacts GitHub by itself; "Check now" still works when you
press it.

### Android app

The image of a release carries the signed Android app in `/usr/share/edrive/app/` (`e-drive.apk` and `app.json`;
`EDRIVE_APP_DIR` points elsewhere, for development). The server offers it to the phones:

- `https://<EDRIVE_DOMAIN>/install` is a public page (no sign-in) with the download button and the steps. **Settings >
  Sessions & devices > Install the Android app** shows its QR code.
- `GET /api/app/android` (version, size, sha256, oldest version the server serves) and `GET /api/app/android/apk` are
  public too. Android only installs an update signed with the same key as the app already on the phone.

`edge` images, local builds and releases made without the signing secrets have no app: the page says so. **A
binary-only update keeps the app of the image**: run `docker compose pull && docker compose up -d` to get the app of
the new release. If the new binary no longer serves the app of the image, the server logs a warning at start.

To release with the app, set the four repository secrets described in `apps/mobile/README.md`
(`ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`); the tag must be
`vX.Y.Z` with a minor and a patch of at most 99 (the Android version code is `X*10000 + Y*100 + Z`). The oldest app
version a server serves is `apps/server/internal/mobileapp/min-app-version`.

The `api` number of `release.json` comes from `api/VERSION`; raise it on each breaking change of the HTTP API.

Updates and problems also show up in the notification bell of the web UI (backup failures, new releases, new duplicate groups).

## 7. Thumbnails (images and videos) and document text

The app extracts the metadata of photos and videos (pure Go) and generates their grid thumbnails with two
external tools, found in the `PATH` at start-up:

| Tool | Used for | Alpine | Debian / Ubuntu |
|---|---|---|---|
| `vipsthumbnail` (libvips) | every image, and the final thumbnail of a video | `apk add vips-tools` (+ `vips-heif` for HEIC and AVIF) | `apt install libvips-tools` (HEIC/AVIF need `libheif1`, usually pulled in) |
| `ffmpeg` | the poster frame of a video | `apk add ffmpeg` | `apt install ffmpeg` |
| `pdftotext` (poppler-utils) | the text of PDF files (first 20 pages), for the content search | `apk add poppler-utils` | `apt install poppler-utils` |

The image built from `deploy/app/Dockerfile` already contains them. They only matter if you run the `edrive`
binary directly, or build your own image (e.g. a minimal alpine one): install the packages above there.
Without them the app works as usual, the log says so at WARN
(`thumbnails: vipsthumbnail not found ...`, `documents: pdftotext not found ...`), and the affected files keep their
type icon (a PDF is then found by its name only). Once the tools are installed, restart the app: the files that were
waiting for them are processed.

The text of documents (PDF, Word, Excel, PowerPoint, OpenDocument, plain text and Markdown) is extracted in the
background, one file at a time, and stored in the space's database (`<state>/spaces/<id>.db`, roughly 1.5 times the size
of the text). Office and text files need no tool. Nothing is ever written in your spaces.

Thumbnails (about 30 to 60 KB each) are cached in `<state>/cache/thumbs` (the `edrive_state` volume). The cache can
be deleted at any time: what is missing is generated again when needed. Nothing is ever written in your spaces.

## 8. Public links and the activity log

Right-click a file or folder in the web UI and choose **Share link…**. Every link expires (at most
`EDRIVE_LINK_MAX_DAYS`, 90 by default) and can have a password, a download limit and a view-only mode. Visitors need no
account: the link opens a small server-rendered page at `https://<EDRIVE_DOMAIN>/p/<token>`.

- The address is shown **once**, when the link is created. The server stores only a hash of it, so a leaked database
  cannot be turned into working links. Lost the address? **Shared links** → *New address* replaces it (the old one stops
  working at once).
- A link follows the file or folder when you rename or move it, and stops working when the item is trashed or deleted.
  Revoke a link from the **Shared links** page.
- A folder link is read-only and never reveals anything above the shared folder.
- Keep access logs of your reverse proxy free of the token: the app logs `/p/-` instead of the address; see the
  commented `log` block in `Caddyfile` if you enable Caddy access logs.
- Pictures shown on a public page are re-encoded without EXIF or GPS data. **Originals are served as they are**: a
  visitor allowed to download gets the file with all its metadata.

The **Activity** page lists the security events (sign-ins and failures, account changes, link creation and accesses,
trash and restores, settings). Link visitors are recorded with their address truncated (`203.0.113.0`). Events are kept
`EDRIVE_AUDIT_RETENTION` (one year by default; `0` keeps them forever). Passwords, tokens and codes are never recorded.

The security controls and how each one is verified are listed in [`docs/security-checklist.md`](../docs/security-checklist.md).

## 9. Import from Google (Takeout)

The **Import** page (in the sidebar) is a wizard: pick a source (a public link, the import folder or a drive of the host), then the destination, check, import. It brings in files from a link, a drive or the import folder; with a Google Takeout it also brings in your Google Photos (with their dates, places and albums) and your Google Drive
files from a [Google Takeout](https://takeout.google.com). Nothing is ever deleted at Google, and e-drive never asks for
your Google password or session. Google Drive files can also be copied with `rclone` into a mounted folder and adopted as
a space; the Takeout is the only complete way to get Google Photos out.

### Get the archives

1. On takeout.google.com choose **Google Photos** and **Drive** (a product you leave out is not exported), the format
   `.zip` and the largest part size (50 GB). Google prepares the archives and mails you a link, valid about a week.
2. Download **all** the parts (`takeout-<date>-001.zip`, `-002.zip`, ...). The Import page warns when a number is
   missing from a series. A part may hold a photo while its JSON file is in another part: import them together.
3. Make them visible to e-drive, in one of two ways.

**A folder of the server (mode B).** Put the archives in a folder of the host and mount it into the container: uncomment
the `/import` line of `docker-compose.yml` and set `EDRIVE_IMPORT_DIR=/import` in `.env`.

```yaml
      - /mnt/import:/import:ro      # drop ":ro" to let e-drive delete the archives after the import
```

The folder can be a share of your NAS. An already **extracted** Takeout also works: pick its folder on the Import page.
e-drive recognizes a Takeout by its layout (a top `Takeout/` folder, `Google Photos/` or `Google Drive/` folders, or the
`archive_browser.html` page), archive by archive; anything else is imported as plain files (see section 10). Links inside
the folder are never followed, and nothing outside it is read. The data folder (`/data`) is not an import source. The archives are read **where they are**, one entry at a time, never extracted to disk: you need room for the
photos in the destination space, not for a second copy.

**A public link (mode C).** Paste the address of an archive that downloads straight away: your own web server, a Dropbox
share link, any public file. e-drive downloads it into `<state>/tmp/import` (resuming with HTTP Range after an
interruption, giving up after a minute without data) and reads it from there; the download is deleted after a successful
import. Caveats:

- The links that Google mails you (and Google Drive share pages) need your Google session: they do not work. Download
  the archives and use mode B, or put them on a server of yours.
- Only **https** is accepted (`EDRIVE_IMPORT_ALLOW_HTTP=true` also allows http). Before every connection, redirections
  included, the address is resolved and refused when it is private, loopback, link-local (cloud metadata), carrier-grade
  NAT, multicast or reserved; the proxy variables are ignored. At most 5 redirections, never from https to http.
- An archive larger than `EDRIVE_IMPORT_MAX_DOWNLOAD` (256 GiB by default) or than the free space of the state volume is
  refused before it is stored. The announced and the real size are both checked.
- The container needs Internet access: it has it on the `front` network of the compose file.

Google Drive over OAuth (mode A, "Add to Drive" in Takeout, then connect e-drive to it) is shown on the Import page as not
available yet: it needs an OAuth client of your own.

### Run it

Choose the archives (or paste the addresses), the destination **space and folder** for Google Photos and for Google
Drive (either can be left out), then press **Simulate**: the whole Takeout is read and nothing is written. The report
says how many files would be imported and how many are already there, what is not imported (Gmail, Calendar, the Google
Photos trash...), the errors, and whether the destination has room. Then **Import**; the page follows the progress. A
cancelled, failed or interrupted job (the server restarted) is **resumed** from the history: what was done is kept, what
failed is tried again, and nothing is imported twice. The report is kept in the history and can be downloaded as JSON.
Every job is recorded in the activity log (`import.start`, `import.finish`, `import.cancel`).

What the import does:

- **Photos**: with *keep the folders*, the Takeout layout is kept under your folder (`Photos from 2020`, one folder per
  album); with *file by date*, photos go to `YYYY/MM` of their capture date. Albums of Google Photos become e-drive
  albums (an existing album of the same name is reused). The JSON files are **not** written into the space: the capture
  time, position and description are kept in the database. The capture time shown in Photos is, in this order, the
  EXIF/QuickTime date of the file, then the date of the JSON, then the modification time of the file. Edited pictures
  (`-edited`) use the JSON of the original; the long names that Google truncates (`...supplemental-metadata.json` cut to
  fit 51 characters, `IMG_1(1).JPG` with `IMG_1.JPG(1).json`) are matched.
- **Drive**: the files are imported as they are, under your folder, with their dates. Google Docs, Sheets and Slides
  arrive as Office files if you chose so in Takeout.
- **Duplicates**: a file whose content (BLAKE3) is already in the destination space is skipped, and still joins its
  album. The duplicates inside the Takeout itself (a picture in its year folder and in an album) are skipped the same way.
  Empty files are always imported.
- **Safety**: entries that leave the archive (`../`), absolute paths, links and devices are refused and reported; an archive
  that expands beyond its limits (4 TiB in all, 256 GiB per file, 2 million entries, a compression ratio over 1000 to 1)
  is not read. Everything enters the space through its normal write path, one file at a time, so a scan and the index
  stay consistent.
- **Delete the archives** (mode B, off by default): after an import that ended without any error, the archive **files** of
  the import folder that were part of it are deleted. Never a folder, never a file outside the import folder, never after a
  simulation, never after an error. The folder must be mounted writable for this.

On a small machine: a simulation reads and hashes everything, so it takes as long as the import minus the writes; a `.tgz`
has to be decompressed twice (once to read the JSON files, once to import), prefer `.zip`; the memory used grows with the number of files (a few hundred bytes for each photo, for the JSON index).


## 10. Importing from a USB drive

The Import page is not only for Google: it brings in the files, folders and archives of the **import folder**, or the file
behind a direct download link, always from outside e-drive. A drive plugged into the host is the typical case.

1. Mount the drives of the host into the container: in `docker-compose.yml`, uncomment

   ```yaml
         - /media:/import:ro,rslave
   ```

   and set `EDRIVE_IMPORT_DIR=/import` in `.env`. `/media` is where desktop Linux mounts removable drives
   (`/media/<user>/<label>`; on some systems `/run/media/<user>`: use that path). `rslave` makes drives plugged in
   later show up without restarting the container. Without a mounting service on the host, mount the drive by hand
   (`mount /dev/sdb1 /mnt/usb`) and use `/mnt/usb:/import:ro`.
2. Open **Import**, choose **Import folder or drive**: each mounted drive is shown as a card with its size. Tick the
   drive, a folder, files or archives, pick the destination space and folder, run the check, then import.

A folder is imported **with its structure** under the destination folder; a single file is imported as it is; system
files (`Thumbs.db`, `.DS_Store`, the recycle bin) are skipped. Only archives that look like a Google Takeout get the
Google treatment (dates and places from the JSON files, albums). Dates are, in this order, the EXIF date of the file,
the Takeout JSON date, then the modification time. A file already in the destination (same content) is skipped.

The `:ro` mount protects the drive: e-drive never writes there. The option to delete archives after an import is only
offered when the import folder is writable (mount it without `:ro`).

## 11. Licences and SBOM

e-drive is free software under the GNU AGPL v3 (`LICENSE`). The third-party code it ships, with its licences, is listed in
[`THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md): the Go modules and web packages inside the `edrive` binary, and the
Alpine packages of the image (`ffmpeg`, `vips`, `poppler`, `rsync`, `ssh`... run as separate programs). The same text is
embedded in the binary:

```sh
docker compose exec app edrive licenses          # prints it
```

or **Settings > System > About > Third-party licences** in the web UI (`/api/licenses`, after sign-in).

Every container image has an SPDX software bill of materials (CI artifact `edrive-sbom.spdx.json`), and each GitHub
release carries an SPDX SBOM of the `edrive-linux-amd64` and `edrive-linux-arm64` binaries, plus the notices file.