# e-drive

A self-hosted alternative to Google Drive and Google Photos, for one person, built to run on modest hardware
(down to a Raspberry Pi 3).

> **Status: under development.** Not ready for real data yet: start with a test disk or a copy of your files.

## What it does

- **Your files stay plain files.** e-drive indexes the folders you mount (`/data/<name>`) and never writes its own
  data in them: a `ls`, `rsync` or SMB share keeps working without it.
- **Drive:** browse, upload (resumable), rename, move, trash, versions, favourites, full-text search in documents
  (PDF, Office, text), an opt-in To sort folder that receives your phone's uploads, with suggestions of where to file each item.
- **Photos:** timeline by date, albums, lightbox, HEIC/RAW previews, Live Photos, videos.
- **Duplicates:** exact copies and similar pictures, with suggestions; nothing is deleted without confirmation.
- **Sharing:** public links with expiry, password and download limits.
- **Import wizard:** bring files in from a public link, from the import folder or from a USB drive plugged into the
  server, with a dry run first. A Google Takeout (Photos and Drive) keeps its dates, places and albums.
- **Notifications:** a bell in the web UI for backup failures, available updates and new duplicate groups.
- **Android app:** installed from your own instance, paired by QR code; photo and file backup, browsing, and sending files from
  the share menu.
- **Security:** single account, mandatory two-factor authentication (TOTP), audit log.
- **Backups:** nightly consistent copies of the databases, and an optional rsync backup in dated snapshots to
  another disk or machine, with a restore from the UI.
- **Updates in three channels:** the server binary (one click, with automatic fallback if it does not start), the
  Docker image (OS layer and tools) and the mobile app, each reported in Settings > System > Updates.
- **Interface in English and French**, WCAG 2.2 AA tested.
- **Free software:** AGPL-3.0, with the licences of all third-party components listed and an SBOM published with
  each release.

## Install

Docker Compose on Linux (amd64 or arm64), with a published image: see [deploy/README.md](deploy/README.md). In short:

```sh
git clone https://github.com/madagaga/e-drive && cd e-drive/deploy
cp .env.example .env        # set EDRIVE_DOMAIN, PUID and PGID
# add your disks under app.volumes in docker-compose.yml, as /mnt/hd1/data:/data/hd1
docker compose up -d
docker compose logs app | grep setup_token   # then open https://<EDRIVE_DOMAIN>
```

The guide also covers a remote Caddy over a VPN, backups and restores, updates, USB drives, Google Takeout and the
security controls.

## Documentation

All the documents are indexed in [docs/index.md](docs/index.md): the deployment guide, design decisions (ADRs), the
security checklist, accessibility and third-party notices. See also the [changelog](CHANGELOG.md) and the
[upgrade guide](docs/upgrading.md) (backing up, upgrading, rolling back).

## Development

| Part | Stack | Where |
|---|---|---|
| Server | Go (stdlib `net/http`, SQLite, single static binary with the web UI embedded) | [apps/server](apps/server/README.md) |
| Web UI | Vue 3 + TypeScript + Vite, built with bun | [apps/web](apps/web/README.md) |
| API | hand-written OpenAPI; the TypeScript types and the Dart client are generated from it | [api/openapi.yaml](api/openapi.yaml) |
| Design decisions | ADRs and security checklist | [docs](docs/index.md) |

After changing `api/openapi.yaml`, regenerate the web types with `bun run gen:api` in `apps/web` (CI checks that they are
up to date); the Dart client is produced by `bash scripts/gen-api-dart.sh` (Docker required).

After changing the Go or web dependencies, regenerate the third-party notices with `bash scripts/gen-notices.sh`
(Docker required); CI checks that they are up to date.

## License

[GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0). Third-party code: see
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).