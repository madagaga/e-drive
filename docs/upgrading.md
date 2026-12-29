# Upgrading e-drive

This page covers upgrading to a new release, backing up first, and going back. The release notes are in
[CHANGELOG.md](../CHANGELOG.md); the full deployment guide is [deploy/README.md](../deploy/README.md) (section 6,
Update).

A release (`vX.Y.Z`) updates up to three things: the `edrive` server binary, the Docker image (OS layer, helper tools
such as ffmpeg and vips, entrypoint), which also carries the Android app, and that app on your phones.
**Settings > System > Updates** shows the state of each.

## 1. Before you upgrade: back up the databases

Your files are plain files on your disks and are never modified by an upgrade. What only e-drive knows (account, links,
albums, favourites, trash, versions, indexes) lives in the state volume (`edrive_state`, mounted at
`/var/lib/edrive`, set by `EDRIVE_STATE_DIR`):

| What | Where |
|---|---|
| System database (account, settings, links, federation, notifications) | `<state>/system.db` |
| One database per space | `<state>/spaces/<space-id>.db` |
| Consistent database copies (nightly and on demand) | `<state>/backups/db/<timestamp>/` |
| Updated server binary and its bookkeeping | `<state>/bin/` |
| Update check result | `<state>/update.json` |

Do not copy the live `*.db` files by hand: SQLite files that are being written are not safe to copy. Instead:

1. Open **Settings > Backup** and press **Copy now**. This writes a consistent copy of `system.db` and of every space
   database to `<state>/backups/db/<timestamp>/` (the same copy runs nightly at 02:00 server time).
2. Note the name of the new copy (for example `2026-12-15T020000Z`; `docker compose run --rm app edrive restore list`
   lists them).
3. Copy that folder somewhere outside the state volume (another disk or machine). If you use the integrated rsync
   backup, a snapshot also holds a fresh copy of the databases.

## 2. Upgrade

### Docker image (all channels)

```sh
cd e-drive/deploy
docker compose pull app
docker compose up -d app
```

`docker-compose.yml` uses `ghcr.io/madagaga/e-drive:latest`, which follows the newest release tag. Use this path when the
release needs a newer image (Settings shows "Image update required") and to get new OS packages and helper tools. If the
image you pull has the same or a newer version than a binary previously installed from the settings page, that stored
binary is ignored and removed, so the image binary runs.

If you build the image yourself: update the sources, then `docker compose build app && docker compose up -d app`.

### Server binary only (Settings > System > Updates)

1. Press **Check now** (the server also checks once a day unless you turned the check off). Only a request to the GitHub
   releases of `madagaga/e-drive` is made, over https.
2. When a newer version is available and the image is recent enough, press **Update the binary**. The server downloads
   `edrive-linux-<arch>` into `<state>/bin/`, checks its sha256 against `release.json`, runs it once to check its
   version, puts it in place and restarts. The container restart policy brings it back, and the entrypoint runs the
   stored binary instead of the one of the image as long as it is newer than the image.
3. If the release needs a newer image, the button is not offered: the page says "Image update required"; use the image
   upgrade above.

This only works from the published image, on linux/amd64 or linux/arm64, and with a writable state volume. It does not
work for a local build.

### If the new binary does not start

The entrypoint counts the starts of `edrive serve` in `<state>/bin/failures`; the server removes that file after one
minute of healthy running. After **three** starts that never got there, the entrypoint runs the image binary again,
leaves `<state>/bin/reverted`, and Settings and the alerts say so. The updated binary is not tried again until a new
update is installed.

You can also go back yourself at any time with the **Back to the image's binary** button (it removes `bin/edrive*` and
restarts), or without the web UI:

```sh
docker compose run --rm --no-deps --user 1000:1000 --entrypoint sh app -c 'rm -f /var/lib/edrive/bin/edrive*'
docker compose restart app
```

Use your `PUID:PGID` instead of `1000:1000` if you changed them. This works even when the app container keeps
restarting.

This automatic fallback and button change the **binary** only. They do not undo database changes (see below).

## 3. Roll back

### Binary

Use the button or the command above. If you pulled a new image and want the previous one, see the next paragraph.

### Image

Pin the previous image tag in `deploy/docker-compose.yml` instead of `latest`:

```yaml
image: ghcr.io/madagaga/e-drive:v0.1.0   # the release tag you want to go back to
```

then `docker compose up -d app`. Image tags are the release tags, with the leading `v` (`edge` follows `main`, and
`latest` the newest release); the list is on
[GHCR](https://github.com/madagaga/e-drive/pkgs/container/e-drive). While an older tag is pinned, Settings keeps
offering the newer release; turn the check off with `EDRIVE_UPDATE_CHECK=false` if it bothers you.

### Databases: migrations are forward-only

At each start, the server applies any new schema migrations (goose, `Up` only) to `system.db` and to every space
database. The application never runs a `Down` migration, and there is no command to do so: the `Down` sections in
the migration files exist but nothing calls them. Do not edit database files by hand to undo a migration.

The server does not check whether a database was already migrated by a **newer** release: it applies the migrations it
knows, ignores the ones it does not, and carries on. An older version running on a newer schema may therefore start but
misbehave or fail later on a table or column it does not know about. So going back to an older version after a start
of a newer one means restoring the database copy you made before upgrading:

```sh
docker compose stop app
docker compose run --rm app edrive restore list
docker compose run --rm app edrive restore system <copy> --yes
docker compose run --rm app edrive restore space <space-id> <copy> --yes     # for each space
docker compose up -d app                                                     # with the older image pinned
docker compose exec app edrive scan <space> --force                          # bring each restored space index up to date
```

`<copy>` is a name shown by `restore list`. Each restore checks the copy with `PRAGMA integrity_check`, keeps the file it
replaces as `<name>.before-restore`, and refuses to run while the server has the database open. Changes made after the
copy (uploads indexed, links, albums, favourites) are lost from the index; the files on your disks are untouched, and the
scan picks them up again.

Make sure the copy comes from before the upgrade, and restore the system database and every space database from the
same copy.

## Checklist

1. Settings > Backup > Copy now; copy the new `backups/db/<timestamp>/` folder elsewhere.
2. Read the [changelog](../CHANGELOG.md).
3. `docker compose pull app && docker compose up -d app`, or **Update the binary** in Settings.
4. Open Settings > System > Updates and check the version.
5. Something wrong: roll back the binary (button), then if needed pin the previous image tag and restore the database
   copy from step 1.
