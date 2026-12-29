import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:e_drive_api/e_drive_api.dart' as api;

import '../api_client.dart';
import 'models.dart';

/// Answer to a thumbnail request.
sealed class ThumbAnswer {}

class ThumbBytes extends ThumbAnswer {
  ThumbBytes(this.bytes);
  final Uint8List bytes;
}

/// Being generated: ask again after [retryAfter].
class ThumbPending extends ThumbAnswer {
  ThumbPending(this.retryAfter);
  final Duration retryAfter;
}

/// There will never be one for this content.
class ThumbNone extends ThumbAnswer {}

/// The bytes of a file being downloaded.
class DownloadStream {
  const DownloadStream(this.chunks, this.length);

  final Stream<Uint8List> chunks;
  final int? length;
}

/// The read-only server calls of the browsing screens. Failures are [ApiFailure]s.
abstract interface class LibraryApi {
  Future<Map<Category, CategoryTotal>> categoryTotals({String? space});
  Future<List<RecentFolder>> recent();
  Future<List<SpaceInfo>> spaces();
  Future<ItemPage> browse({
    Category? category,
    String? space,
    bool inbox = false,
    String? cursor,
  });

  /// The photo timeline. [before] starts at an older date; [cursor] wins over it.
  Future<ItemPage> photos({String? cursor, DateTime? before});
  Future<List<MonthCount>> photoMonths(int tzOffsetMinutes);
  Future<List<FileItem>> folder(String spaceId, String path);
  Future<List<FileItem>> search(
    String query, {
    Category? category,
    CancelToken? cancel,
  });
  Future<List<FileItem>> favorites();
  Future<List<AlbumInfo>> albums();
  Future<List<FileItem>> album(String id);
  Future<List<LinkInfo>> links();
  Future<ReceivingState> receiving();
  Future<MediaInfo> mediaInfo(FileItem item);

  Future<ThumbAnswer> thumbnail(
    FileItem item, {
    required bool large,
    CancelToken? cancel,
  });

  /// URL of the original, for the video player ([headers] authenticates it).
  Uri contentUri(FileItem item);
  Map<String, String> get headers;

  Future<DownloadStream> download(FileItem item, CancelToken cancel);
}

/// [LibraryApi] on the app's authenticated [ApiClient].
class HttpLibraryApi implements LibraryApi {
  HttpLibraryApi(this._client);

  final ApiClient _client;

  static const browsePageSize = 120;
  static const photosPageSize = 200;

  api.DefaultApi get _api => _client.defaultApi;

  Future<T> _guard<T>(Future<Response<T>> Function() call) async {
    try {
      final data = (await call()).data;
      if (data == null) throw const ApiFailure(ApiFailureKind.server);
      return data;
    } catch (e) {
      throw ApiFailure.from(e);
    }
  }

  @override
  Future<Map<Category, CategoryTotal>> categoryTotals({String? space}) async {
    final res = await _guard(() => _api.getKindStats(space: space));
    return {
      for (final k in res.kinds)
        _category(k.kind): CategoryTotal(count: k.count, bytes: k.bytes),
    };
  }

  @override
  Future<List<RecentFolder>> recent() async {
    final res = await _guard(() => _api.listRecentFiles(limit: 10));
    return [
      for (final g in res.groups)
        RecentFolder(
          spaceId: g.spaceId,
          spaceName: g.spaceName,
          path: g.folderPath,
          name: g.folderName,
          count: g.count,
          items: [for (final i in g.items) _browseItem(i)],
        ),
    ];
  }

  @override
  Future<List<SpaceInfo>> spaces() async {
    // Read as raw JSON: the capacity is not in the generated client, and older instances do not send it.
    final res = await _guard(() => _client.dio.get<dynamic>('/api/spaces'));
    try {
      return [
        for (final s in ((res as Map)['items'] as List).cast<Map>())
          SpaceInfo(
            id: s['id'] as String,
            name: s['name'] as String,
            state:
                SpaceState.values.asNameMap()[s['status']] ??
                SpaceState.offline,
            capacity: SpaceCapacity.fromJson(s['capacity']),
          ),
      ];
    } catch (e) {
      throw ApiFailure(ApiFailureKind.server, cause: e);
    }
  }

  @override
  Future<ItemPage> browse({
    Category? category,
    String? space,
    bool inbox = false,
    String? cursor,
  }) async {
    final res = await _guard(
      () => _api.browseFiles(
        kind: category?.name,
        space: space,
        source_: inbox ? 'inbox' : null,
        cursor: cursor,
        limit: browsePageSize,
      ),
    );
    return ItemPage([
      for (final i in res.items) _browseItem(i),
    ], res.nextCursor);
  }

  @override
  Future<ItemPage> photos({String? cursor, DateTime? before}) async {
    final res = await _guard(
      () => _api.listPhotos(
        cursor: cursor,
        before: cursor == null ? before?.toUtc() : null,
        limit: photosPageSize,
      ),
    );
    return ItemPage([for (final p in res.items) _photo(p)], res.nextCursor);
  }

  @override
  Future<List<MonthCount>> photoMonths(int tzOffsetMinutes) async {
    final res = await _guard(
      () => _api.getPhotosSummary(tzOffset: tzOffsetMinutes),
    );
    return [for (final m in res.months) MonthCount(m.year, m.month, m.count)];
  }

  @override
  Future<List<FileItem>> folder(String spaceId, String path) async {
    final res = await _guard(() => _api.listNodes(id: spaceId, path: path));
    return [for (final n in res.items) _node(n, spaceId)];
  }

  @override
  Future<List<FileItem>> search(
    String query, {
    Category? category,
    CancelToken? cancel,
  }) async {
    final res = await _guard(
      () => _api.searchNodes(
        q: query,
        kind: category?.name,
        limit: 200,
        cancelToken: cancel,
      ),
    );
    return [for (final h in res.items) _hit(h)];
  }

  @override
  Future<List<FileItem>> favorites() async {
    final res = await _guard(() => _api.listFavorites());
    return [for (final h in res.items) _hit(h)];
  }

  @override
  Future<List<AlbumInfo>> albums() async {
    final res = await _guard(() => _api.listAlbums());
    return [
      for (final a in res.items)
        AlbumInfo(
          id: a.id,
          name: a.name,
          count: a.count,
          cover: a.cover == null ? null : _photo(a.cover!),
        ),
    ];
  }

  @override
  Future<List<FileItem>> album(String id) async {
    final res = await _guard(() => _api.getAlbum(albumId: id));
    return [for (final p in res.items) _photo(p)];
  }

  @override
  Future<List<LinkInfo>> links() async {
    final res = await _guard(() => _api.listLinks());
    return [
      for (final l in res.items)
        LinkInfo(
          name: l.name,
          path: l.path,
          state: LinkState.values.byName(l.status.name),
          expiresAt: l.expiresAt.toLocal(),
          isFolder: l.kind.name == 'folder',
        ),
    ];
  }

  @override
  Future<ReceivingState> receiving() async {
    final res = await _guard(() => _api.getReceivingFolder());
    return ReceivingState(
      enabled: res.enabled,
      pending: res.pending,
      blocked: res.problem != null,
    );
  }

  @override
  Future<MediaInfo> mediaInfo(FileItem item) async {
    final d = await _guard(
      () => _api.getMediaInfo(id: item.spaceId, nodeId: item.id),
    );
    final camera = [
      d.cameraMake,
      d.cameraModel,
    ].whereType<String>().where((s) => s.isNotEmpty).join(' ');
    return MediaInfo(
      name: d.name,
      size: d.size,
      date: (d.takenAt ?? d.mtime).toLocal(),
      folderPath: d.folderPath,
      spaceName: d.spaceName,
      camera: camera.isEmpty ? null : camera,
      width: d.width,
      height: d.height,
    );
  }

  @override
  Future<ThumbAnswer> thumbnail(
    FileItem item, {
    required bool large,
    CancelToken? cancel,
  }) async {
    try {
      final res = await _client.dio.get<List<int>>(
        '/api/spaces/${item.spaceId}/nodes/${item.id}/thumb',
        queryParameters: {
          if (large) 'size': 'large',
          if (item.thumbKey != null) 'v': item.thumbKey,
        },
        cancelToken: cancel,
        // Generating the large version of a big picture on a small server takes a while.
        options: Options(
          responseType: ResponseType.bytes,
          headers: {'Accept': 'image/webp,image/*'},
          receiveTimeout: large ? const Duration(minutes: 1) : null,
        ),
      );
      if (res.statusCode == 202) {
        final s = int.tryParse(res.headers.value('retry-after') ?? '') ?? 1;
        return ThumbPending(Duration(seconds: s.clamp(1, 10)));
      }
      final data = res.data;
      if (data == null || data.isEmpty) return ThumbNone();
      return ThumbBytes(data is Uint8List ? data : Uint8List.fromList(data));
    } catch (e) {
      final f = ApiFailure.from(e);
      if (f.kind == ApiFailureKind.notFound) return ThumbNone();
      throw f;
    }
  }

  @override
  Uri contentUri(FileItem item) => _client.baseUrl.replace(
    path: '${_client.baseUrl.path}/api/spaces/${item.spaceId}/files',
    queryParameters: {'path': item.path, 'inline': '1'},
  );

  @override
  Map<String, String> get headers => _client.authHeaders;

  @override
  Future<DownloadStream> download(FileItem item, CancelToken cancel) async {
    try {
      final res = await _client.dio.get<ResponseBody>(
        '/api/spaces/${item.spaceId}/files',
        queryParameters: {'path': item.path},
        cancelToken: cancel,
        options: Options(
          responseType: ResponseType.stream,
          headers: {'Accept': '*/*'},
          receiveTimeout: const Duration(minutes: 2),
        ),
      );
      final body = res.data!;
      return DownloadStream(
        body.stream,
        int.tryParse(res.headers.value('content-length') ?? ''),
      );
    } catch (e) {
      throw ApiFailure.from(e);
    }
  }

  static Category _category(api.FileKind k) => Category.values.byName(k.name);

  static bool _wantsThumb(String status) =>
      status != 'unsupported' && status != 'failed';

  /// [category] is what the server said, when it did.
  static FileItem _node(
    api.Node n,
    String spaceId, {
    String? spaceName,
    Category? category,
    String? snippet,
  }) {
    final folder = n.kind == api.NodeKindEnum.folder;
    final media = n.media;
    final guessed =
        category ??
        (media == null
            ? categoryOfName(n.name)
            : media.kind == api.MediaKindEnum.video
            ? Category.videos
            : Category.images);
    final picture =
        !folder && (guessed == Category.images || guessed == Category.videos);
    return FileItem(
      spaceId: spaceId,
      spaceName: spaceName,
      id: n.id,
      name: n.name,
      path: n.path,
      isFolder: folder,
      size: folder ? null : n.size,
      date: (media?.takenAt ?? n.mtime).toLocal(),
      category: folder ? Category.other : guessed,
      favorite: n.favorite,
      mime: media?.mime,
      thumbKey: media?.thumbKey,
      // Without a media block (search, favourites) ask anyway: the server answers 404 when there is none.
      hasThumbnail:
          picture && (media == null || _wantsThumb(media.thumbStatus.name)),
      durationMs: media?.durationMs,
      snippet: snippet,
    );
  }

  static FileItem _browseItem(api.BrowseItem i) => _node(
    i.node,
    i.spaceId,
    spaceName: i.spaceName,
    category: _category(i.fileKind),
  );

  static FileItem _hit(api.SearchHit h) => _node(
    h.node,
    h.spaceId,
    spaceName: h.spaceName,
    snippet: h.snippet?.replaceAll(RegExp('[\u0002\u0003]'), ''),
  );

  static FileItem _photo(api.Photo p) => FileItem(
    spaceId: p.spaceId,
    id: p.id,
    name: p.name,
    path: p.path,
    date: p.takenAt.toLocal(),
    category: p.kind == api.PhotoKindEnum.video
        ? Category.videos
        : Category.images,
    favorite: p.favorite,
    mime: p.mime,
    thumbKey: p.thumbKey,
    hasThumbnail: _wantsThumb(p.thumbStatus.name),
    durationMs: p.durationMs,
  );
}
