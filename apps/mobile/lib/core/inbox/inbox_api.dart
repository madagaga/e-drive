import 'package:dio/dio.dart';

import '../api_client.dart';
import '../backup/backup_remote.dart';
import '../library/models.dart';

/// Where the instance suggests to file an entry.
class InboxSuggestion {
  const InboxSuggestion({
    required this.spaceId,
    required this.spaceName,
    required this.path,
    this.newFolder = false,
    this.reason = '',
    this.reasonCode = '',
    this.reasonParams = const {},
  });

  final String spaceId;
  final String spaceName;
  final String path;

  /// The folder does not exist yet; accepting creates it.
  final bool newFolder;

  /// English text, used when [reasonCode] is not known.
  final String reason;
  final String reasonCode;
  final Map<String, Object?> reasonParams;
}

/// A file, or a folder taken as a whole, waiting to be sorted.
class InboxEntry {
  const InboxEntry({
    required this.item,
    required this.spaceName,
    this.readOnly = false,
    this.children = 0,
    this.suggestion,
  });

  final FileItem item;
  final String spaceName;

  /// Its space does not accept changes: it can only be left where it is.
  final bool readOnly;

  /// Number of entries of a folder.
  final int children;
  final InboxSuggestion? suggestion;

  String get key => item.key;
}

class InboxListing {
  const InboxListing({
    required this.spaceId,
    required this.path,
    required this.entries,
  });

  /// The receiving folder.
  final String spaceId;
  final String path;
  final List<InboxEntry> entries;

  /// Whether a folder is the receiving folder or inside it: nothing can be sorted there.
  bool isInside(String space, String folder) =>
      space == spaceId &&
      (path == '/' || folder == path || folder.startsWith('$path/'));
}

/// The server calls of "Sort one by one". Failures are [ApiFailure]s; a server that does not let a phone sort
/// answers 403.
abstract interface class InboxApi {
  Future<InboxListing> list();

  /// The spaces, to choose a destination among the writable ones.
  Future<List<RemoteSpace>> spaces();

  /// Files an entry, in the suggested folder unless a destination is given. True when it goes to another space: the
  /// server moves it in the background and it cannot be undone.
  Future<bool> accept(
    String spaceId,
    String nodeId, {
    String? destinationSpaceId,
    String? destinationPath,
  });

  /// Leaves the entry where it is.
  Future<void> dismiss(String spaceId, String nodeId);

  /// Undoes [accept] or [dismiss].
  Future<void> undo(String spaceId, String nodeId);

  /// Moves the entry to the trash. Returns the id of the trash item, for [restore].
  Future<String> trash(String spaceId, String nodeId);

  Future<void> restore(String spaceId, String trashId);
}

/// [InboxApi] over the app's authenticated [ApiClient], on raw JSON.
class HttpInboxApi implements InboxApi {
  HttpInboxApi(this._client);

  final ApiClient _client;

  Dio get _dio => _client.dio;

  Future<T> _guard<T>(Future<T> Function() call) async {
    try {
      return await call();
    } catch (e) {
      throw ApiFailure.from(e);
    }
  }

  static String _entry(String spaceId, String nodeId, String action) =>
      '/api/spaces/$spaceId/inbox/$nodeId/$action';

  @override
  Future<InboxListing> list() => _guard(() async {
    final res = await _dio.get<Map<String, dynamic>>('/api/inbox');
    final data = res.data!;
    return InboxListing(
      spaceId: data['space_id'] as String,
      path: data['path'] as String,
      entries: [
        for (final raw in (data['items'] as List).cast<Map<String, dynamic>>())
          _parse(raw),
      ],
    );
  });

  static InboxEntry _parse(Map<String, dynamic> j) {
    final node = j['node'] as Map<String, dynamic>;
    final media = node['media'] as Map<String, dynamic>?;
    final name = node['name'] as String;
    final folder = node['kind'] == 'folder';
    final category = folder
        ? Category.other
        : switch (media?['kind']) {
            'video' => Category.videos,
            null => categoryOfName(name),
            _ => Category.images,
          };
    final thumb = media?['thumb_status'];
    final suggestion = j['suggestion'] as Map<String, dynamic>?;
    return InboxEntry(
      spaceName: j['space_name'] as String,
      readOnly: j['read_only'] as bool,
      children: j['children'] as int,
      item: FileItem(
        spaceId: j['space_id'] as String,
        spaceName: j['space_name'] as String,
        id: node['id'] as String,
        name: name,
        path: node['path'] as String,
        isFolder: folder,
        size: folder ? null : node['size'] as int?,
        date: DateTime.parse(node['mtime'] as String).toLocal(),
        category: category,
        mime: media?['mime'] as String?,
        thumbKey: media?['thumb_key'] as String?,
        hasThumbnail:
            (category == Category.images || category == Category.videos) &&
            thumb != 'unsupported' &&
            thumb != 'failed',
      ),
      suggestion: suggestion == null
          ? null
          : InboxSuggestion(
              spaceId: suggestion['space_id'] as String,
              spaceName: suggestion['space_name'] as String,
              path: suggestion['path'] as String,
              newFolder: suggestion['new_folder'] as bool,
              reason: suggestion['reason'] as String,
              reasonCode: suggestion['reason_code'] as String? ?? '',
              reasonParams:
                  (suggestion['reason_params'] as Map?)
                      ?.cast<String, Object?>() ??
                  const {},
            ),
    );
  }

  @override
  Future<List<RemoteSpace>> spaces() => HttpBackupRemote(_client).spaces();

  @override
  Future<bool> accept(
    String spaceId,
    String nodeId, {
    String? destinationSpaceId,
    String? destinationPath,
  }) => _guard(() async {
    final res = await _dio.post<Map<String, dynamic>>(
      _entry(spaceId, nodeId, 'accept'),
      data: {
        'destination_space_id': ?destinationSpaceId,
        'destination_path': ?destinationPath,
      },
    );
    return res.data?['job'] != null;
  });

  @override
  Future<void> dismiss(String spaceId, String nodeId) =>
      _guard(() => _dio.post<void>(_entry(spaceId, nodeId, 'dismiss')));

  @override
  Future<void> undo(String spaceId, String nodeId) =>
      _guard(() => _dio.post<void>(_entry(spaceId, nodeId, 'undo')));

  @override
  Future<String> trash(String spaceId, String nodeId) => _guard(() async {
    final res = await _dio.post<Map<String, dynamic>>(
      _entry(spaceId, nodeId, 'trash'),
    );
    return res.data!['id'] as String;
  });

  @override
  Future<void> restore(String spaceId, String trashId) => _guard(
    () => _dio.post<void>('/api/spaces/$spaceId/trash/$trashId/restore'),
  );
}
