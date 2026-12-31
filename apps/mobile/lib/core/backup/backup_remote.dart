import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';

import '../api_client.dart';

class RemoteSpace {
  const RemoteSpace({
    required this.id,
    required this.name,
    required this.writable,
  });

  final String id;
  final String name;

  /// Active and not read-only.
  final bool writable;
}

class CheckResult {
  const CheckResult({
    required this.present,
    required this.complete,
    this.deleted = const {},
  });

  /// Lowercase hashes the server already holds.
  final Set<String> present;

  /// Lowercase hashes of contents the user deleted on the instance (none with an older server).
  final Set<String> deleted;
  final bool complete;
}

class PatchResult {
  const PatchResult(this.offset, {this.finalPath});

  /// Bytes the server holds after the request.
  final int offset;

  /// Set by the request that completed the upload.
  final String? finalPath;
}

/// The server calls the backup needs. Failures are [ApiFailure]s.
abstract interface class BackupRemote {
  Future<List<RemoteSpace>> spaces();

  /// Whether the receiving folder ("To sort") is on and takes files right now.
  Future<bool> toSortReady();

  /// Creates the folder and its missing parents; existing folders are fine.
  Future<void> ensureFolder(String spaceId, String path);

  Future<CheckResult> check(List<String> hashes);

  /// tus creation. Returns the upload URL. Without [spaceId] and [parentPath] (both or neither) the file goes to the
  /// receiving folder of the instance.
  Future<String> createUpload({
    required String? spaceId,
    required String? parentPath,
    required String filename,
    required int size,
  });

  /// Offset the server holds for an upload, or null when the upload no longer exists.
  Future<int?> offset(String uploadUrl);

  Future<PatchResult> patch(String uploadUrl, int offset, Uint8List chunk);
}

/// [BackupRemote] over the app's authenticated [ApiClient] (bearer token, no CSRF header).
class HttpBackupRemote implements BackupRemote {
  HttpBackupRemote(this._client);

  final ApiClient _client;

  Dio get _dio => _client.dio;

  static const _tus = {'Tus-Resumable': '1.0.0'};

  Future<T> _guard<T>(Future<T> Function() call) async {
    try {
      return await call();
    } catch (e) {
      throw ApiFailure.from(e);
    }
  }

  @override
  Future<List<RemoteSpace>> spaces() => _guard(() async {
    final res = await _dio.get<Map<String, dynamic>>('/api/spaces');
    final items = (res.data?['items'] as List?) ?? const [];
    return [
      for (final raw in items.cast<Map<String, dynamic>>())
        RemoteSpace(
          id: raw['id'] as String,
          name: raw['name'] as String,
          writable:
              raw['status'] == 'active' && (raw['read_only'] as bool?) != true,
        ),
    ];
  });

  @override
  Future<bool> toSortReady() => _guard(() async {
    final res = await _dio.get<Map<String, dynamic>>('/api/receiving-folder');
    return res.data?['enabled'] == true && res.data?['problem'] == null;
  });

  @override
  Future<void> ensureFolder(String spaceId, String path) async {
    var parent = '/';
    for (final name in path.split('/').where((s) => s.isNotEmpty)) {
      try {
        await _dio.post<void>(
          '/api/spaces/$spaceId/folders',
          data: {'parent_path': parent, 'name': name},
        );
      } on DioException catch (e) {
        // 409: it exists already (or differs only by case). A real problem shows when the upload is created.
        if (e.response?.statusCode != 409) throw ApiFailure.from(e);
      }
      parent = parent == '/' ? '/$name' : '$parent/$name';
    }
  }

  @override
  Future<CheckResult> check(List<String> hashes) => _guard(() async {
    final res = await _dio.post<Map<String, dynamic>>(
      '/api/uploads/check',
      data: {'hashes': hashes},
    );
    final present = (res.data?['present'] as List?) ?? const [];
    final deleted = (res.data?['deleted'] as List?) ?? const [];
    return CheckResult(
      present: {for (final h in present) (h as String).toLowerCase()},
      deleted: {for (final h in deleted) (h as String).toLowerCase()},
      complete: (res.data?['complete'] as bool?) ?? false,
    );
  });

  static String _meta(Map<String, String> m) => m.entries
      .map((e) => '${e.key} ${base64.encode(utf8.encode(e.value))}')
      .join(',');

  @override
  Future<String> createUpload({
    required String? spaceId,
    required String? parentPath,
    required String filename,
    required int size,
  }) => _guard(() async {
    final res = await _dio.post<void>(
      '/api/uploads/',
      options: Options(
        headers: {
          ..._tus,
          'Upload-Length': '$size',
          'Upload-Metadata': _meta({
            'space_id': ?spaceId,
            'parent_path': ?parentPath,
            'filename': filename,
          }),
        },
      ),
    );
    final location = res.headers.value('location');
    if (location == null) {
      throw StateError('tus creation answered without a Location');
    }
    return _resolve(location);
  });

  /// Keeps path and query of the Location, whatever scheme and host a reverse proxy made the server believe in.
  String _resolve(String location) {
    final loc = Uri.parse(location);
    return _client.baseUrl
        .replace(
          path: loc.path.startsWith('/') ? loc.path : '/${loc.path}',
          query: loc.hasQuery ? loc.query : null,
        )
        .toString();
  }

  @override
  Future<int?> offset(String uploadUrl) async {
    try {
      final res = await _dio.head<void>(
        uploadUrl,
        options: Options(headers: _tus),
      );
      return int.tryParse(res.headers.value('upload-offset') ?? '');
    } on DioException catch (e) {
      final code = e.response?.statusCode;
      if (code == 404 || code == 410 || code == 403) return null;
      throw ApiFailure.from(e);
    }
  }

  @override
  Future<PatchResult> patch(
    String uploadUrl,
    int offset,
    Uint8List chunk,
  ) => _guard(() async {
    final res = await _dio.patch<void>(
      uploadUrl,
      data: Stream<List<int>>.value(chunk),
      options: Options(
        headers: {
          ..._tus,
          'Upload-Offset': '$offset',
          Headers.contentTypeHeader: 'application/offset+octet-stream',
          Headers.contentLengthHeader: '${chunk.length}',
        },
        // A chunk on a slow uplink takes longer than the client's default timeouts.
        sendTimeout: const Duration(minutes: 5),
        receiveTimeout: const Duration(minutes: 2),
      ),
    );
    final newOffset =
        int.tryParse(res.headers.value('upload-offset') ?? '') ??
        offset + chunk.length;
    final path = res.headers.value('x-edrive-path');
    return PatchResult(
      newOffset,
      finalPath: path == null ? null : Uri.decodeComponent(path),
    );
  });
}
