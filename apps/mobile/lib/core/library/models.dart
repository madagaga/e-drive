/// What the browsing screens show. The wire models are the generated ones of `e_drive_api`; [LibraryApi] maps them to
/// these, because a file arrives in four different shapes (folder node, browse item, photo, search hit) and the screens
/// need one.
library;

/// Kind of a file, as the server classes it (from the extension).
enum Category { images, videos, documents, audio, archives, other }

/// A file or a folder.
class FileItem {
  const FileItem({
    required this.spaceId,
    required this.id,
    required this.name,
    required this.path,
    required this.date,
    required this.category,
    this.spaceName,
    this.isFolder = false,
    this.size,
    this.favorite = false,
    this.mime,
    this.thumbKey,
    this.hasThumbnail = false,
    this.durationMs,
    this.snippet,
  });

  final String spaceId;
  final String id;
  final String name;

  /// Path inside the space, starting with `/`.
  final String path;

  /// Capture date when known, else the modification date; in local time.
  final DateTime date;
  final Category category;
  final String? spaceName;
  final bool isFolder;

  /// Unknown for the entries of the photo timeline.
  final int? size;
  final bool favorite;
  final String? mime;

  /// Content key of the thumbnail; makes its cache entry immutable.
  final String? thumbKey;

  /// Whether asking for a thumbnail makes sense.
  final bool hasThumbnail;
  final int? durationMs;

  /// Text around a content match of the search, with the markers removed.
  final String? snippet;

  String get key => '$spaceId/$id';

  bool get isVideo => !isFolder && category == Category.videos;
  bool get isImage => !isFolder && category == Category.images;

  /// Shown by the full-screen viewer; everything else has a details screen.
  bool get isMedia => isImage || isVideo;

  /// Folder that holds the item.
  String get parentPath => parentOf(path);

  static String parentOf(String path) {
    final i = path.lastIndexOf('/');
    return i <= 0 ? '/' : path.substring(0, i);
  }
}

/// The category the server would give a file of this name, for the answers that do not say it.
Category categoryOfName(String name) {
  final dot = name.lastIndexOf('.');
  final ext = dot < 0 ? '' : name.substring(dot + 1).toLowerCase();
  if (const {
    'jpg',
    'jpeg',
    'png',
    'gif',
    'webp',
    'avif',
    'bmp',
    'heic',
    'heif',
    'tif',
    'tiff',
    'dng',
    'cr2',
    'nef',
    'arw',
  }.contains(ext)) {
    return Category.images;
  }
  if (const {
    'mp4',
    'm4v',
    'mov',
    'avi',
    'mkv',
    'webm',
    '3gp',
    'mts',
    'm2ts',
  }.contains(ext)) {
    return Category.videos;
  }
  if (const {
    'pdf',
    'doc',
    'docx',
    'xls',
    'xlsx',
    'ppt',
    'pptx',
    'odt',
    'ods',
    'odp',
    'txt',
    'md',
    'csv',
    'rtf',
    'html',
    'htm',
    'epub',
  }.contains(ext)) {
    return Category.documents;
  }
  if (const {
    'mp3',
    'flac',
    'm4a',
    'aac',
    'ogg',
    'opus',
    'wav',
    'wma',
  }.contains(ext)) {
    return Category.audio;
  }
  if (const {
    'zip',
    'tar',
    'gz',
    '7z',
    'rar',
    'bz2',
    'xz',
    'tgz',
  }.contains(ext)) {
    return Category.archives;
  }
  return Category.other;
}

/// One page of a cursor-paged listing.
class ItemPage {
  const ItemPage(this.items, [this.nextCursor]);

  final List<FileItem> items;
  final String? nextCursor;
}

class CategoryTotal {
  const CategoryTotal({required this.count, required this.bytes});

  final int count;
  final int bytes;
}

enum SpaceState { active, suspended, offline }

/// Size of the disk behind a space.
class SpaceCapacity {
  const SpaceCapacity({required this.totalBytes, required this.freeBytes});

  final int totalBytes;
  final int freeBytes;

  /// Null unless [json] holds both figures and they make sense.
  static SpaceCapacity? fromJson(Object? json) {
    if (json is! Map) return null;
    final total = json['total_bytes'], free = json['free_bytes'];
    if (total is! int || free is! int || total <= 0 || free < 0) return null;
    return SpaceCapacity(totalBytes: total, freeBytes: free);
  }

  double get usedFraction => (1 - freeBytes / totalBytes).clamp(0.0, 1.0);
}

class SpaceInfo {
  const SpaceInfo({
    required this.id,
    required this.name,
    required this.state,
    this.capacity,
  });

  /// Null on an older instance, or when the server does not know it.
  final SpaceCapacity? capacity;

  final String id;
  final String name;
  final SpaceState state;
}

/// A folder that received files lately, with its newest ones.
class RecentFolder {
  const RecentFolder({
    required this.spaceId,
    required this.spaceName,
    required this.path,
    required this.name,
    required this.count,
    required this.items,
  });

  final String spaceId;
  final String spaceName;
  final String path;
  final String name;
  final int count;
  final List<FileItem> items;
}

class ReceivingState {
  const ReceivingState({
    required this.enabled,
    required this.pending,
    this.blocked = false,
  });

  final bool enabled;
  final int pending;

  /// Enabled, but uploads would be refused right now (its space is offline or read-only).
  final bool blocked;
}

class AlbumInfo {
  const AlbumInfo({
    required this.id,
    required this.name,
    required this.count,
    this.cover,
  });

  final String id;
  final String name;
  final int count;
  final FileItem? cover;
}

enum LinkState { active, expired, revoked, exhausted, broken, consumed }

class LinkInfo {
  const LinkInfo({
    required this.name,
    required this.path,
    required this.state,
    required this.expiresAt,
    required this.isFolder,
  });

  final String name;
  final String path;
  final LinkState state;
  final DateTime expiresAt;
  final bool isFolder;
}

/// Details of a picture or a video.
class MediaInfo {
  const MediaInfo({
    required this.name,
    required this.size,
    required this.date,
    required this.folderPath,
    required this.spaceName,
    this.camera,
    this.width,
    this.height,
  });

  final String name;
  final int size;
  final DateTime date;
  final String folderPath;
  final String spaceName;
  final String? camera;
  final int? width;
  final int? height;
}

class MonthCount {
  const MonthCount(this.year, this.month, this.count);

  final int year;
  final int month;
  final int count;
}
