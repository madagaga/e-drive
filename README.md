# e-drive

A self-hosted alternative to Google Drive and Google Photos, for one person, built to run on modest hardware
(down to a Raspberry Pi 3).

> **Status: under development.** Not ready for real data yet: start with a test disk or a copy of your files.

## What it does

- **Your files stay plain files.** e-drive indexes the folders you mount (`/data/<name>`) and never writes its own
  data in them: a `ls`, `rsync` or SMB share keeps working without it.
- **Drive:** browse, upload (resumable), rename, move, trash, versions, favourites, full-text search in documents
  (PDF, Office, text), an Inbox to sort incoming files.
- **Photos:** timeline by date, albums, lightbox, HEIC/RAW previews, Live Photos, videos.
- **Duplicates:** exact copies and similar pictures, with suggestions; nothing is deleted without confirmation.
- **Sharing:** public links with expiry, password and download limits.
- **Security:** single account, mandatory two-factor authentication (TOTP), audit log.
- **Backups:** nightly consistent copies of the databases, and an optional rsync backup in dated snapshots to
  another disk or machine.
- **Google Takeout import:** from a folder or a link, with dates and albums.

## Install

See [deploy/README.md](deploy/README.md) (Docker Compose, Linux amd64 or arm64).

## Development

| Part | Stack | Where |
|---|---|---|
| Server | Go (stdlib `net/http`, SQLite, single static binary with the web UI embedded) | [apps/server](apps/server/README.md) |
| Web UI | Vue 3 + TypeScript + Vite, built with bun | [apps/web](apps/web/README.md) |
| API | hand-written OpenAPI | [api/openapi.yaml](api/openapi.yaml) |
| Design decisions | ADRs and security checklist | [docs](docs) |

## License

[GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0).
