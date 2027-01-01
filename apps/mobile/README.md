# e-drive for Android

Flutter companion app of a self-hosted e-drive instance. This first version pairs the phone with an instance (by QR
code, or by typing the address and the code), keeps the device token in the Android Keystore, and has four tabs: Home and Photos
to browse the instance (see "Browsing"), Uploads and Account. It also backs up the phone's pictures, videos and chosen
folders in the background (see "Phone backup"). Android only for now.

- Package id `io.github.madagaga.edrive`, min SDK 26 (Android 8.0).
- Material 3 with the e-drive design tokens (`lib/theme/tokens.dart` mirrors `apps/web/src/styles/tokens.css`).
- English and French (`lib/l10n/*.arb`, generated into `lib/l10n/gen`, committed).
- The API client is generated from `api/openapi.yaml` (`packages/e_drive_api`, see below).

## How pairing works

1. In the web UI: Settings â€º Sessions & devices â€º Add a phone. A QR code (`edrive://pair?u=<instance URL>&c=<code>`) is
   shown, with the code as text underneath.
2. In the app: aim the camera at it (or open the link `edrive://pair?...` on the phone, or tap "Enter the address by
   hand" and type the address and the code).
3. The app claims the code (`POST /api/devices/pair/claim`) and polls (`/api/devices/pair/poll`) every 2 s while the
   owner allows or denies the phone in the web UI. On approval it receives its token once and stores it with
   `flutter_secure_storage` (Android Keystore).
4. Every later call carries `Authorization: Bearer <token>`. A `401` means the device was revoked: the app forgets the
   token and returns to the pairing screen. "Unpair this phone" (Account) calls `DELETE /api/devices/{id}` first.

### Plain http on a LAN

Instances on a local network are often served over plain `http://` (`http://192.168.1.20:8080`). Android blocks
cleartext traffic by default, so `res/xml/network_security_config.xml` permits it for every host, which self-hosting on
a LAN needs. The bearer token travels in the clear on such a connection: use https as soon as the instance is reachable
from outside your network.

## Phone backup

Settings (Uploads tab, or Account): a master switch, the phone's media folders (Android buckets) each with an
on/off switch and an optional destination (space and folder), and the conditions (Wi-Fi only, charging only, videos).
Without a destination of its own a folder goes to the default space, in `Phone/<phone name>/<folder name>`.

How it works (`lib/core/backup/`):

- **Scheduling**: `workmanager` runs the engine every 15 minutes (periodic) and on "Back up now" (one-off), with the
  constraints of the settings (unmetered network, charging). Both are promoted to a `dataSync` foreground service
  with an ongoing notification ("Backing up 12 of 340") so long transfers are not killed; WorkManager persists the
  schedule across reboots.
- **Engine** (`BackupEngine`): scans the selected folders (metadata only), hashes new files with BLAKE3 (pure Dart,
  `hashlib`, in an isolate), asks `POST /api/uploads/check` which hashes the server already holds, and uploads the
  others with tus (8 MiB chunks). Everything is written to a local SQLite database as it goes (`sqflite`): the hash
  of each file (reused while its size and modification time do not change), and for each upload its URL and offset,
  so a run killed at any point resumes after the last chunk (`HEAD` gives the offset the server holds). The check also
  lists the contents you deleted on the instance: those files are not sent again (unless they change on the phone) and
  are shown apart, not as backed up.
- **Kept current**: at most once a day, at the end of a run that was not interrupted, the files already handled are
  compared again (1000 hashes per request): deleted on the instance since, they are marked so; restored, they count as
  already present again; nothing is ever queued or sent by this pass. A file that was waiting or had failed, with no
  upload in progress, is also compared again before being sent.
- **Media**: `photo_manager`; the originals are read in place (no re-encoding, same file name) with
  `ACCESS_MEDIA_LOCATION`, so GPS tags are kept. "Selected photos only" access (Android 14) works but shows a warning.
- **Other folders** (`FileFolders`): any folder of the shared storage the user adds (Downloads, documents...), read
  directly, subfolders included and kept in the destination. Hidden and temporary files (`.crdownload`, `.part`...)
  are left out, and a file changed in the last 30 seconds waits for a later run. Android 11+ requires the all files access
  (`MANAGE_EXTERNAL_STORAGE`), asked only when the first folder is added; the photo backup works without it, and the
  reverse. The app only reads. `Android/data` and `Android/obb` are closed by Android itself.
- **Revocation**: a `401` stops the engine; the app goes back to pairing the next time it is opened.

The server does not take a modification time with an upload, so uploaded files get the upload time as mtime.

## Sharing to e-drive

e-drive is in the Android share sheet for one or several files (`ACTION_SEND`, `ACTION_SEND_MULTIPLE`). A confirmation
screen lists them and shows the destination: "To sort" when the instance has its receiving folder enabled, else the
default space of the backup, else the user picks a space and folder. The last choice is remembered (Account tab,
"Destination of shared files"). Send returns to the app the files came from.

How it works (`lib/core/share/`):

- **Copy first**: Android only lends access to a shared file, so each one is streamed into the app's private storage
  (`MainActivity.kt`, after a free space check). Only `content://` URIs of other apps are accepted. Names are sanitized.
  The copy is deleted once uploaded, found on the instance already, or removed; orphans are purged at the next start.
- **Upload**: a WorkManager job of its own (`edrive.share.send`), with the same tus transfer, duplicate check and
  remote as the backup. It needs any network: the backup's switch, "Wi-Fi only" and "charging only" do not apply. Its
  queue is a separate database (`edrive_share.db`), so shares and backup runs cannot disturb each other.
- Plain text and links are not accepted. The manifest lists the accepted types and cannot ask for an attached file, so
  a single `.txt` (or `.html`) file announced as `text/plain` (`text/html`) is not offered to e-drive either; several
  files at once always are.

## Browsing

Only "To sort" can be acted on (see "Sort one by one"). Everywhere else browsing is read-only: nothing is deleted,
moved, renamed, shared or marked as favourite from the phone.

- **Home**: search, recent folders, categories with their size, collections (favourites, "To sort", albums, public
  links) and spaces (number and size of files; a usage bar and "X free of Y" when the instance gives the capacity of
  the disk, nothing otherwise).
- **Categories**: a tab per source, files by day, grid or list, cursor pagination. **Spaces**: folder by folder.
- **Photos**: the whole timeline by month and day, with a jump to any month. Only the rows on screen are built.
- **Viewer**: the 1920 px version of a picture (pinch or double tap to zoom), videos streamed with range requests,
  details (name, size, date, folder, camera). Other files have a details screen.
- **Thumbnails** (`lib/core/library/thumbnails.dart`): four requests at a time, the latest asked first, dropped when the
  tile scrolls away; kept in the app's cache directory (150 MB, least recently used first out), emptied on unpairing.
- **Downloads**: streamed into the Downloads folder through MediaStore (Android 10+) or into a document the user picks
  (Android 8 and 9), so no storage permission. They run while the app is open; there is no background service.

## Sort one by one

The "To sort" screen has a "Sort one by one" button when something is waiting (`lib/features/inbox/`). The entries come
one at a time with their picture or video, the suggested folder and its reason. Each can be filed in the suggestion or
in another folder, moved to the trash, left where it is or skipped, with buttons only (no swipe).

Decisions are sent in the background, one at a time, while the next entry is shown; a refused one makes its entry
undecided again and is said. They can be undone, except a move to another space. Taps are ignored for 300 ms after the
entry changed, and leaving waits for what is being sent. The calls are in `lib/core/inbox/inbox_api.dart` (raw JSON on
the app's client). An instance that does not let a phone sort answers 403, and the app asks to update it.

## Account and app lock

The Account tab groups the instance and its connection state, the phone backup, the destination of shared files,
appearance (same as the phone, light, dark), the thumbnail cache (size and "Clear"), the system notification settings,
the app lock, the version, updates, open-source licences and unpairing.

The **app lock** is off by default. When on, the app asks for a fingerprint, a face or the phone's screen lock at a cold
start and after more than a minute in the background (`local_auth`; this is why `MainActivity` is a
`FlutterFragmentActivity`). Turning it on or off asks too. The window is flagged secure meanwhile: no preview in the
recent apps and no screenshot. A shared file or a pairing link waits for the unlock. If the phone no longer has any
screen lock, the app says so and turns its lock off. It protects access to the app only: nothing is encrypted by it,
and the background backup runs as usual.

On Android 8 to 11 the launch screen follows the theme of the phone, not the one chosen in the app.

## App updates

The instance can offer the Android app it was released with (`GET /api/app/android` and `.../apk`; older instances do
not, and then nothing shows). The app checks at start and at most once a day while in the foreground.

- A newer version shows a banner on Home (closed once per version) and a row in Account.
- A version older than the instance's `min_app` shows a blocking screen, with the update and unpairing. The background
  backup keeps its queue.
- The APK is downloaded to the app's private cache, its size and SHA-256 are compared with what the instance announced,
  and `DeviceChannel.kt` checks the package name, the signing certificate and the version code before handing it to the
  Android installer. The token is only sent to the paired instance (redirects are not followed). The file is deleted
  afterwards, and leftovers at the next start.

## Version numbering

`versionName` is the version of the release (`x.y.z`) and `versionCode` is `major * 10000 + minor * 100 + patch`
(0.4.0 is 400). The release build sets both (`--build-name`, `--build-number`); `pubspec.yaml` keeps `0.1.0+1` for
development builds. Android refuses an update whose code is not higher than the installed one.

## Icons

The launcher icon is adaptive, drawn from vector drawables after `apps/web/public/favicon.svg`, with a monochrome layer
for themed icons. The notifications use `drawable/ic_notification.xml`. `workmanager` takes the small icon of its
foreground notification from the application's icon and offers no setting, so `EDriveApplication` answers
`getApplicationInfo()` with the monochrome one.

## Build without installing anything: Docker

The Flutter and Android SDKs are never installed on the host. `scripts/flutter-docker.sh` runs any command in a
throwaway `ghcr.io/cirruslabs/flutter` container (pinned to the version of CI), with the repository mounted and the pub
and Gradle caches in two named volumes. The image is amd64 only: on an arm64 machine it runs under emulation and is
slow (about 10 to 15 minutes for the first release build, about 5 minutes for `build_runner`).

From the repository root (Git Bash, WSL or Linux; the paths are the same inside the container):

```sh
# 1. The API client: generator output is committed, the built_value part (*.g.dart) is built once.
bash apps/mobile/scripts/flutter-docker.sh bash -c 'cd ../../packages/e_drive_api && flutter pub get && dart run build_runner build --delete-conflicting-outputs'

# 2. The app.
bash apps/mobile/scripts/flutter-docker.sh flutter pub get
bash apps/mobile/scripts/flutter-docker.sh flutter analyze
bash apps/mobile/scripts/flutter-docker.sh flutter test

# 3. An APK (universal: 64-bit and 32-bit ARM). Debug key unless android/key.properties exists.
bash apps/mobile/scripts/flutter-docker.sh flutter build apk --release --target-platform android-arm,android-arm64
# -> apps/mobile/build/app/outputs/flutter-apk/app-release.apk  (copy it to the phone, allow "install unknown apps")
```

After editing an `.arb` file run `flutter gen-l10n` the same way and commit `lib/l10n/gen`. Free the disk when you are
done: `docker volume rm edrive-mobile-pub edrive-mobile-gradle`.

## The generated API client

`packages/e_drive_api` is a `dart-dio` (built_value) client generated by OpenAPI Generator from `api/openapi.yaml`.
Only the operations the app calls are generated (`OPERATIONS` in `scripts/gen-api-dart.sh`): the whole spec is about 700 files with built_value and the app needs none of the
rest. To add an endpoint, add its `operationId` (and its inline schemas, named `<operationId>_request` and
`<operationId>_<status>_response`) to `OPERATIONS` and `MODELS` in `scripts/gen-api-dart.sh`, then:

```sh
bash scripts/gen-api-dart.sh          # needs Docker only
```

CI (`ci.yml`, job `openapi`) regenerates it and fails if the committed files differ, like the TypeScript types of the
web app. The `*.g.dart` files are built, not committed (`.gitignore`).

## CI and the signed APK

`.github/workflows/mobile.yml` (on changes under `apps/mobile`, `packages/e_drive_api`, the spec) checks formatting and
localisation files, runs `flutter analyze` and `flutter test`, builds a release APK and uploads it as the workflow
artifact `e-drive-android-apk`, to try a branch.

On a `v*` tag, the `apk` job of `ci.yml` builds the APK of the release with its version, checks that it carries the
release key, puts it in the `app` image (the instance serves it, see "App updates", and its page `/install` offers it to
phones) and attaches it to the GitHub release. Without the secrets below, the release is made without the APK.

Both use `.github/actions/flutter-setup`, which pins the Flutter version (keep `scripts/flutter-docker.sh` equal), and
`.github/actions/android-apk`. The oldest app version an instance accepts is in
`apps/server/internal/mobileapp/min-app-version`.

The APK is one universal file with `arm64-v8a` and `armeabi-v7a` (phones of self-hosters vary, and a single file is the
simplest to sideload); x86 is left out. Per-ABI split APKs would be about half the size each but require choosing one.

### Release keystore

The release key is yours alone; losing it means users must uninstall to update. Generate it once, in a container:

```sh
docker run --rm -it -v "$PWD:/out" -w /out eclipse-temurin:17-jre keytool -genkeypair -v \
  -keystore e-drive-release.keystore -alias edrive -keyalg RSA -keysize 4096 -validity 10000
# answer the prompts and choose a password; keep e-drive-release.keystore and the passwords in your password manager
base64 -w0 e-drive-release.keystore > e-drive-release.keystore.b64      # PowerShell: [Convert]::ToBase64String([IO.File]::ReadAllBytes("e-drive-release.keystore"))
```

Then add four repository secrets (Settings â€º Secrets and variables â€º Actions):

| Secret                      | Value                                         |
| --------------------------- | --------------------------------------------- |
| `ANDROID_KEYSTORE_BASE64`   | the content of `e-drive-release.keystore.b64` |
| `ANDROID_KEYSTORE_PASSWORD` | the keystore password                         |
| `ANDROID_KEY_ALIAS`         | `edrive` (the `-alias` above)                 |
| `ANDROID_KEY_PASSWORD`      | the key password (the same one if you gave only one) |

Without them (and on pull requests from forks) `mobile.yml` signs with the debug key: fine to try the APK, not to
distribute it. To sign a local build, create `android/key.properties` (gitignored) next to the keystore copied to
`android/app/`:

```properties
storeFile=e-drive-release.keystore
storePassword=...
keyAlias=edrive
keyPassword=...
```

Never commit the keystore or `key.properties`.

## Layout

```
lib/
  main.dart, app.dart          entry point; the root widget (pair screen or app, deep links)
  core/                        ApiClient (bearer, timeouts, 401), credentials storage, Session, deep links, device name
  core/library/                browsing: API mapping, pagination, day index, thumbnail cache, downloads
  core/share/                  files shared to the app: queue, upload engine, destination, name sanitizing, scheduling
  core/inbox/                  the server calls of "Sort one by one"
  core/backup/                 phone backup: engine, tus client, media and file access, SQLite store, settings, WorkManager worker
  features/pairing/            link parsing, PairingFlow (state machine), PairController, pair and manual entry screens
  features/backup/             backup settings screen, Uploads tab
  features/inbox/              "Sort one by one": controller and screen
  features/browse/             Home, category, folder, photos, search, viewer and download screens
  features/share/              confirmation screen, destination picker, rows of the Uploads tab
  features/shell/              bottom bar, Account (settings, unpair)
  features/lock/               app lock and its screen
  features/update/             update panel, "too old" screen
  core/update/                 versions, the instance's update endpoints, download and verification
  theme/                       design tokens and Material 3 themes
  l10n/                        ARB files and generated localisations
test/                          unit tests (link parsing, state machine, client, session) and widget tests
```

## Third-party components (direct dependencies, versions of `pubspec.lock`)

| Package                    | Version | Licence      | Use                                            |
| -------------------------- | ------- | ------------ | ---------------------------------------------- |
| `dio`                      | 5.11.1  | MIT          | HTTP client                                    |
| `mobile_scanner`           | 7.5.1   | BSD-3-Clause | QR scanning, with ML Kit bundled in the app (no Google Play services; ML Kit itself is Google's proprietary SDK under its own terms) |
| `flutter_secure_storage`   | 10.3.4  | BSD-3-Clause | token in the Android Keystore                  |
| `app_links`                | 7.2.2   | Apache-2.0   | `edrive://` deep links                         |
| `device_info_plus`         | 12.4.0  | BSD-3-Clause | phone model for the device name                |
| `workmanager`              | 0.10.10 | MIT          | periodic and one-off background runs, foreground service |
| `photo_manager`            | 3.12.0  | Apache-2.0   | media library access                           |
| `sqflite`                  | 2.4.8   | BSD-2-Clause | local backup database (hashes, queue, settings) |
| `hashlib`                  | 4.2.4   | BSD-3-Clause | BLAKE3 (pure Dart) for the duplicate check     |
| `flutter_local_notifications` | 19.5.0 | BSD-3-Clause | progress text of the ongoing notification   |
| `permission_handler`       | 12.0.1  | MIT          | notification and battery-optimisation permissions |
| `path`                     | 1.9.1   | BSD-3-Clause | database path                                  |
| `video_player`             | 2.14.1  | BSD-3-Clause | video streaming (ExoPlayer) with the bearer header |
| `local_auth`               | 3.0.4   | BSD-3-Clause | app lock (fingerprint, face, screen lock)      |
| `e_drive_api` (generated)  | 0.0.0   | n/a          | uses `built_value` 8.13.1, `built_collection` 5.1.2 (BSD-3-Clause), `one_of` 1.5.0 (BSD-style) |

Flutter 3.44.0 (Dart 3.12.0). These are not part of `THIRD_PARTY_NOTICES.md` yet (it covers the server and the web UI).