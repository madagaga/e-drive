import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';


/// tests for DefaultApi
void main() {
  final instance = EDriveApi().getDefaultApi();

  group(DefaultApi, () {
    // The files of a kind, newest first
    //
    // The files of every active space (or one) of a kind, newest modification first (then space id, then node id), paged by an opaque cursor that names a position in that order: files that appear or disappear between two requests never cause duplicates or gaps among the others. A client groups the page by day from `node.mtime`. The visibility rules are those of `getKindStats`. Every item carries the size, the date, the favourite flag and, for images and videos, the `media` block with the thumbnail fields (as in folder listings).  With `source=inbox` only the files waiting in the receiving folder are listed (see `getReceivingFolder`): none when the feature is off, and the subfolders are included only when the setting says so; a file the owner already accepted or dismissed is not listed. Spaces that are not active are not queried and are listed in `skipped_spaces`. 
    //
    //Future<BrowsePage> browseFiles({ String kind, String space, String source_, String cursor, int limit }) async
    test('test browseFiles', () async {
      // TODO
    });

    // Claim a pairing with the scanned code (phone)
    //
    // Unauthenticated, and exempt from the CSRF header (the app has no cookie). An unknown, expired or already used code answers `404` (`invalid_pairing_code`) and counts as a failure of the caller's address: like login, 5 failures in 15 minutes lock it for a minute, doubling up to an hour (`429`). The pairing then waits for the owner's decision in the web UI. 
    //
    //Future<ClaimDevicePairing200Response> claimDevicePairing(ClaimDevicePairingRequest claimDevicePairingRequest) async
    test('test claimDevicePairing', () async {
      // TODO
    });

    // Get an album with its items
    //
    // The items in the order of the album. Items whose file has vanished (or whose space is not active) are left out of `items`, not deleted from the album: they come back with the file. `album.count` is the number of items stored. All the items are returned at once. 
    //
    //Future<AlbumView> getAlbum(String albumId) async
    test('test getAlbum', () async {
      // TODO
    });

    // The Android app this instance offers
    //
    // Public: a phone that does not have the app yet has no credential. `HEAD` is accepted too. A server without an app (a development build, a binary outside the image) answers `available: false` with null fields. 
    //
    //Future<AndroidApp> getAndroidApp() async
    test('test getAndroidApp', () async {
      // TODO
    });

    // Authentication state
    //
    // Always public. `setup_required` is true while no account exists; the one-time setup token is then printed in the server log (and in `edrive serve` output). 
    //
    //Future<AuthState> getAuthState() async
    test('test getAuthState', () async {
      // TODO
    });

    // Number and size of the files per kind
    //
    // For every kind of file (images, videos, documents, audio, archives, other; always all six, in that order, with zeros when there is none), the number of files and their total size in bytes, over every active space or one. The kind is decided from the file extension, like the `kind` filter of `searchNodes` (`other` is every file that is none of the others). Folders, tombstoned files, files hidden by the owner and everything below a hidden or tombstoned folder (or a folder named with a leading dot) are not counted. The figures come from one aggregate pass over the index of each space, kept for a couple of minutes: they can lag behind the latest changes by that long. Spaces that are not active are not queried and are listed in `skipped_spaces`. 
    //
    //Future<KindStats> getKindStats({ String space }) async
    test('test getKindStats', () async {
      // TODO
    });

    // Details of an image or a video
    //
    // What the lightbox shows and the listings leave out: camera make and model, the folder, the size on disk and the virtual albums that contain the file. `404` for a node that is not an image or a video. 
    //
    //Future<MediaDetail> getMediaInfo(String id, String nodeId) async
    test('test getMediaInfo', () async {
      // TODO
    });

    // Entries of the timeline per month
    //
    // Counts per calendar month (UTC) across the active spaces, for the scrubber and the section headers, and the number of media still being processed: `indexing` (metadata not extracted yet, not in the timeline) and `thumbnails_pending` (in the timeline, thumbnail still to come). The same exclusions and the same filters as `listPhotos` apply (`space`, `folder`, `favorite`, `kind`, `camera`, `album`, `from`, `to`); `indexing` and `thumbnails_pending` only follow `space`, `folder` and `album`. 
    //
    //Future<PhotosSummary> getPhotosSummary({ String space, String folder, String favorite, String kind, String camera, String q, String album, DateTime from, DateTime to, int tzOffset }) async
    test('test getPhotosSummary', () async {
      // TODO
    });

    // The receiving folder (\"To sort\")
    //
    // An opt-in feature, off by default. The instance has one single receiving folder, somewhere in a space (a folder, or the root of a dedicated space). It receives what has no other destination (the uploads of a phone that name none) and what the user drops there to deal with later; the inbox applies to it and to nothing else. `proposed` is the writable, online space with the most free room, to offer when the feature is turned on. The location is kept while the feature is off. 
    //
    //Future<ReceivingFolder> getReceivingFolder() async
    test('test getReceivingFolder', () async {
      // TODO
    });

    // Server version and instance identifier
    //
    //Future<Version> getVersion() async
    test('test getVersion', () async {
      // TODO
    });

    // List the virtual albums
    //
    // Most recently changed first. The cover is the chosen one, else the first readable item.
    //
    //Future<ListAlbums200Response> listAlbums() async
    test('test listAlbums', () async {
      // TODO
    });

    // List the favourites of every space
    //
    // Most recently added first. Items whose node is gone (deleted, trashed or tombstoned) are not listed. Spaces that are not active are not queried and are listed in `skipped_spaces`. 
    //
    //Future<SearchResult> listFavorites() async
    test('test listFavorites', () async {
      // TODO
    });

    // List the public links
    //
    // Every link of the owner, newest first, whatever its state. The token is never returned again after creation (only a hash is stored). 
    //
    //Future<ListLinks200Response> listLinks() async
    test('test listLinks', () async {
      // TODO
    });

    // List the children of a folder
    //
    // When the mini-scan is enabled (`EDRIVE_MINISCAN`, default true) the direct entries of the folder are first listed on the disk and reconciled with the index (added, updated, removed, moved; not recursive), then the index is returned. The call never waits for a running scan and never touches an offline or suspended space: the index is returned as it is, and `refreshed` / `space_status` tell what happened. 
    //
    //Future<ListNodes200Response> listNodes(String id, { String path, bool includeHidden }) async
    test('test listNodes', () async {
      // TODO
    });

    // The photo timeline of every space
    //
    // The images and videos of all active spaces, newest first: ordered by capture time (descending), then space id, then node id. Only files whose metadata has been extracted are listed. Files below a hidden folder (any path segment starting with `.`) or a tombstoned folder, hidden files, folders named like the cache of an application or of the system (`@eaDir`, `#recycle`, `Thumbs`... see `listPhotoExclusions`) and the folders or spaces that the owner excluded are left out. Spaces that are not active are not queried and are listed in `skipped_spaces`.  Paging is by an opaque cursor that names a position in the order, so media that appear or disappear between two requests never cause duplicates or gaps among the others.  With `space` and `folder` the timeline is restricted to the media directly in one folder of a space (a folder album, see `listFolderAlbums`); `404` when the space or the folder does not exist.  The optional filters `favorite`, `kind`, `camera`, `album`, `from` and `to` narrow the timeline and combine with AND; the order and the cursor paging do not change. `getPhotosSummary` takes the same filters, so the scrubber counts exactly what the filtered timeline lists. 
    //
    //Future<PhotosPage> listPhotos({ String space, String folder, String favorite, String kind, String camera, String q, String album, DateTime from, DateTime to, String cursor, DateTime before, String archived, int limit }) async
    test('test listPhotos', () async {
      // TODO
    });

    // Recently added or modified files, grouped by folder
    //
    // The folders that received or changed files lately, newest group first, each with its newest files. \"Recent\" is the modification time of the files (the time of an upload is the time of its file): the groups and their counts cover the newest 300 files of each space, whatever the size of the library. A group is ordered by its newest file. Hidden files and folders, tombstoned and trashed files are left out. Files carry the same `media` block as folder listings, so thumbnails can be shown. Spaces that are not active are not queried and are listed in `skipped_spaces`. 
    //
    //Future<RecentFiles> listRecentFiles({ String space, int limit, int perFolder }) async
    test('test listRecentFiles', () async {
      // TODO
    });

    // List spaces
    //
    //Future<ListSpaces200Response> listSpaces() async
    test('test listSpaces', () async {
      // TODO
    });

    // Follow a claimed pairing and collect the device token (phone)
    //
    // Unauthenticated; the phone polls every couple of seconds. `state` is `claimed` (waiting for the owner), `denied`, `expired`, or `approved` with `token` and `device_id`, returned exactly once: the following polls answer `collected`. Only the hash of the token is stored; send it as `Authorization: Bearer <token>`. An unknown poll token answers `404` and counts as a failure of the caller's address (see `claimDevicePairing`). 
    //
    //Future<PollDevicePairing200Response> pollDevicePairing(PollDevicePairingRequest pollDevicePairingRequest) async
    test('test pollDevicePairing', () async {
      // TODO
    });

    // Revoke a paired device
    //
    // The token stops working immediately. Allowed with a browser session, or by the device itself (a bearer request whose `id` is its own). 
    //
    //Future revokeDevice(String id) async
    test('test revokeDevice', () async {
      // TODO
    });

    // Search files and folders by name, and documents by content
    //
    // Searches the names of the indexed nodes of every active space (or of one space), then the text extracted from the documents (PDF, docx/xlsx/pptx, odt/ods/odp, txt, md, csv, html...; see `match` and `snippet` of the items). Name matches come first, then content matches ranked by relevance (bm25); a node is listed once, as a name match when both apply. The text of a file is extracted in the background after it is indexed, so a new document is found by its name at once and by its content a little later. Only the first 20 pages of a PDF and the first 1 MiB of text of a document are indexed. The index is the one the listings use, so entries not scanned yet are not found; tombstoned entries and everything below a tombstoned folder are never returned. Matching is case- and diacritic-insensitive; names are split into words on every non-alphanumeric character (`_ - . space`...). Every word of `q` is a prefix match and all words must match (`rep` finds `Report.pdf`, `final docx` finds `Resume_final-v2.docx`). A word of three characters or more is also found anywhere in a name (`annual` finds `MyAnnualReport.pdf`); these names come after the prefix matches. `q` is plain text: quotes, `*`, `-`, `NEAR`, parentheses etc. have no special meaning, and a query without any word returns no item. Results are ordered by relevance, then by name. Spaces that are not active are not queried and are listed in `skipped_spaces`. 
    //
    //Future<SearchResult> searchNodes(String q, { String space, String path, int limit, String kind, bool content }) async
    test('test searchNodes', () async {
      // TODO
    });

  });
}
