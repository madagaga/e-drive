/// A file another app handed over through the share sheet, not copied yet. Everything in it comes from that app.
class IncomingFile {
  const IncomingFile({
    required this.uri,
    required this.name,
    this.size,
    this.mime,
  });

  /// `content://` URI, readable while the app holds the grant of the share.
  final String uri;

  /// Display name, already sanitized.
  final String name;

  /// Null when the other app does not say.
  final int? size;
  final String? mime;
}

/// Where shared files go: the receiving folder ("To sort"), or a folder of a space.
class ShareDestination {
  const ShareDestination.inbox()
    : spaceId = null,
      spaceName = null,
      path = null;

  const ShareDestination.folder(
    String this.spaceId,
    this.spaceName, [
    String this.path = '/',
  ]);

  final String? spaceId;

  /// For display.
  final String? spaceName;

  /// Folder of the space, `/` for its root.
  final String? path;

  bool get isInbox => spaceId == null;

  Map<String, Object?> toJson() => {
    'space_id': spaceId,
    'space_name': spaceName,
    'path': path,
  };

  static ShareDestination fromJson(Map<String, dynamic> j) {
    final space = j['space_id'] as String?;
    if (space == null) return const ShareDestination.inbox();
    return ShareDestination.folder(
      space,
      j['space_name'] as String?,
      (j['path'] as String?) ?? '/',
    );
  }

  @override
  bool operator ==(Object other) =>
      other is ShareDestination &&
      other.spaceId == spaceId &&
      other.path == path;

  @override
  int get hashCode => Object.hash(spaceId, path);
}

enum ShareStatus {
  /// Copied into the app, waiting for its upload (or for the network).
  waiting,

  /// tus upload started; it resumes where it stopped.
  uploading,

  done,

  /// The instance already holds the same content: nothing was sent.
  duplicate,

  /// Refused or unreadable: the copy is kept until the user retries or removes it.
  failed,
}

/// Why a shared file failed, shown on the Uploads tab.
enum ShareFailure {
  /// The destination does not accept it (receiving folder turned off, space offline or read-only, folder gone).
  destination,
  tooLarge,
  rejected,

  /// The private copy is gone or unreadable.
  missing,
}

/// One shared file in the queue.
class ShareItem {
  const ShareItem({
    required this.id,
    required this.name,
    required this.size,
    required this.path,
    required this.destination,
    required this.createdAt,
    this.mime,
    this.status = ShareStatus.waiting,
    this.hash,
    this.uploadUrl,
    this.offset = 0,
    this.failure,
    this.updatedAt = 0,
  });

  final String id;
  final String name;
  final int size;

  /// The private copy, deleted once the file is uploaded, found to be a duplicate, or removed.
  final String path;
  final ShareDestination destination;

  /// Milliseconds since the epoch.
  final int createdAt;
  final String? mime;
  final ShareStatus status;
  final String? hash;
  final String? uploadUrl;
  final int offset;
  final ShareFailure? failure;
  final int updatedAt;

  /// Still needs its copy.
  bool get isOpen =>
      status == ShareStatus.waiting ||
      status == ShareStatus.uploading ||
      status == ShareStatus.failed;

  bool get isPending =>
      status == ShareStatus.waiting || status == ShareStatus.uploading;

  ShareItem copyWith({
    ShareStatus? status,
    String? hash,
    String? uploadUrl,
    int? offset,
    bool clearUpload = false,
    ShareFailure? failure,
    int? updatedAt,
  }) => ShareItem(
    id: id,
    name: name,
    size: size,
    path: path,
    destination: destination,
    createdAt: createdAt,
    mime: mime,
    status: status ?? this.status,
    hash: hash ?? this.hash,
    uploadUrl: clearUpload ? null : (uploadUrl ?? this.uploadUrl),
    offset: clearUpload ? 0 : (offset ?? this.offset),
    // A failure only goes with the failed status.
    failure: failure ?? (status == null ? this.failure : null),
    updatedAt: updatedAt ?? this.updatedAt,
  );

  Map<String, Object?> toRow() => {
    'id': id,
    'name': name,
    'size': size,
    'path': path,
    'space_id': destination.spaceId,
    'space_name': destination.spaceName,
    'folder': destination.path,
    'created_at': createdAt,
    'mime': mime,
    'status': status.name,
    'hash': hash,
    'upload_url': uploadUrl,
    'offset': offset,
    'failure': failure?.name,
    'updated_at': updatedAt,
  };

  static ShareItem fromRow(Map<String, Object?> r) {
    final space = r['space_id'] as String?;
    final failure = r['failure'] as String?;
    return ShareItem(
      id: r['id']! as String,
      name: r['name']! as String,
      size: r['size']! as int,
      path: r['path']! as String,
      destination: space == null
          ? const ShareDestination.inbox()
          : ShareDestination.folder(
              space,
              r['space_name'] as String?,
              (r['folder'] as String?) ?? '/',
            ),
      createdAt: r['created_at']! as int,
      mime: r['mime'] as String?,
      status: ShareStatus.values.byName(r['status']! as String),
      hash: r['hash'] as String?,
      uploadUrl: r['upload_url'] as String?,
      offset: r['offset']! as int,
      failure: failure == null ? null : ShareFailure.values.byName(failure),
      updatedAt: r['updated_at']! as int,
    );
  }
}
