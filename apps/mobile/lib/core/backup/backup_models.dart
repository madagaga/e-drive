/// Where a local file is in the backup pipeline.
enum FileStatus {
  /// Seen in the media library, not hashed yet.
  discovered,

  /// Hashed, not compared with the server yet (the check needs the network).
  hashed,

  /// Absent from the server: waiting for its upload.
  queued,

  /// Upload started (the tus URL and the offset are kept so it can resume).
  uploading,

  /// Uploaded.
  done,

  /// The server already holds the same content (or an earlier file of this phone had it): nothing was sent.
  duplicate,

  /// The user deleted this content on the instance: it is not sent again.
  deleted,

  /// Not backed up on purpose (empty file, file gone before it could be read).
  skipped,

  /// The last attempt failed; retried by the next runs until [BackupEntry.attempts] reaches the limit.
  failed,
}

/// One local media file the engine knows about. The row is also the hash cache: [hash] is valid as long as [size] and
/// [mtime] (the media library's modification time, in seconds) are those of the file.
class BackupEntry {
  const BackupEntry({
    required this.assetId,
    required this.bucketId,
    required this.bucketName,
    required this.title,
    required this.isVideo,
    required this.mtime,
    this.localPath,
    this.size = 0,
    this.hash,
    this.status = FileStatus.discovered,
    this.uploadUrl,
    this.offset = 0,
    this.error,
    this.attempts = 0,
    this.remotePath,
    this.updatedAt = 0,
  });

  final String assetId;
  final String bucketId;
  final String bucketName;

  /// File name as shown by the media library (kept on the server).
  final String title;
  final bool isVideo;

  /// Seconds since the epoch.
  final int mtime;

  /// Direct path to the file when the media library gave enough to build it.
  final String? localPath;
  final int size;
  final String? hash;
  final FileStatus status;

  /// tus upload resource while a transfer is in flight.
  final String? uploadUrl;
  final int offset;
  final String? error;
  final int attempts;

  /// Path of the file on the server once uploaded.
  final String? remotePath;

  /// Milliseconds since the epoch.
  final int updatedAt;

  BackupEntry copyWith({
    int? mtime,
    String? localPath,
    int? size,
    String? hash,
    bool clearHash = false,
    FileStatus? status,
    String? uploadUrl,
    bool clearUpload = false,
    int? offset,
    String? error,
    bool clearError = false,
    int? attempts,
    String? remotePath,
    int? updatedAt,
  }) => BackupEntry(
    assetId: assetId,
    bucketId: bucketId,
    bucketName: bucketName,
    title: title,
    isVideo: isVideo,
    mtime: mtime ?? this.mtime,
    localPath: localPath ?? this.localPath,
    size: size ?? this.size,
    hash: clearHash ? null : (hash ?? this.hash),
    status: status ?? this.status,
    uploadUrl: clearUpload ? null : (uploadUrl ?? this.uploadUrl),
    offset: clearUpload ? 0 : (offset ?? this.offset),
    error: clearError ? null : (error ?? this.error),
    attempts: attempts ?? this.attempts,
    remotePath: remotePath ?? this.remotePath,
    updatedAt: updatedAt ?? this.updatedAt,
  );

  Map<String, Object?> toRow() => {
    'asset_id': assetId,
    'bucket_id': bucketId,
    'bucket_name': bucketName,
    'title': title,
    'is_video': isVideo ? 1 : 0,
    'mtime': mtime,
    'local_path': localPath,
    'size': size,
    'hash': hash,
    'status': status.name,
    'upload_url': uploadUrl,
    'offset': offset,
    'error': error,
    'attempts': attempts,
    'remote_path': remotePath,
    'updated_at': updatedAt,
  };

  static BackupEntry fromRow(Map<String, Object?> r) => BackupEntry(
    assetId: r['asset_id']! as String,
    bucketId: r['bucket_id']! as String,
    bucketName: r['bucket_name']! as String,
    title: r['title']! as String,
    isVideo: (r['is_video']! as int) == 1,
    mtime: r['mtime']! as int,
    localPath: r['local_path'] as String?,
    size: r['size']! as int,
    hash: r['hash'] as String?,
    status: FileStatus.values.byName(r['status']! as String),
    uploadUrl: r['upload_url'] as String?,
    offset: r['offset']! as int,
    error: r['error'] as String?,
    attempts: r['attempts']! as int,
    remotePath: r['remote_path'] as String?,
    updatedAt: r['updated_at']! as int,
  );
}

/// A destination on the server: a folder of a space, or the receiving folder ("To sort"), wherever the instance has it.
class Destination {
  const Destination(String this.spaceId, String this.path);
  const Destination.toSort() : spaceId = null, path = null;

  bool get isToSort => spaceId == null;

  /// Null for the receiving folder, like [path].
  final String? spaceId;

  /// Absolute folder path in the space, `/Phone/Pixel 8/Camera`.
  final String? path;

  @override
  bool operator ==(Object other) =>
      other is Destination && other.spaceId == spaceId && other.path == path;

  @override
  int get hashCode => Object.hash(spaceId, path);
}
