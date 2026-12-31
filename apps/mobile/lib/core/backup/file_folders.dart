import 'dart:io';

import 'package:path/path.dart' as p;

import 'media_source.dart';

// The folders of any files (PDFs, music, documents...) the user adds to the backup, next to the folders of the media
// library. They live in the same settings and the same queue: only their ids tell them apart.

const _folderPrefix = 'dir:';
const _filePrefix = 'file:';

/// Whether a bucket id is a folder of files rather than a folder of the media library.
bool isFileFolder(String bucketId) => bucketId.startsWith(_folderPrefix);

String fileFolderId(String path) => '$_folderPrefix$path';

String fileFolderPath(String bucketId) =>
    bucketId.substring(_folderPrefix.length);

bool isFileAsset(String assetId) => assetId.startsWith(_filePrefix);

/// The folder of a file below the folder it was found in: '' when it is directly in it.
String subfolderOf(String bucketId, String? localPath) {
  if (localPath == null) return '';
  final rel = p.relative(p.dirname(localPath), from: fileFolderPath(bucketId));
  return rel == '.' || rel.startsWith('..') ? '' : rel;
}

/// The one of [folders] that is, holds or is inside [path]: backing both up would handle the same files twice.
String? overlappingFolder(String path, Iterable<String> folders) {
  for (final f in folders) {
    if (p.equals(f, path) || p.isWithin(f, path) || p.isWithin(path, f)) {
      return f;
    }
  }
  return null;
}

/// Reads the shared storage of the phone directly. It needs the "all files access" of Android.
class FileFolders {
  FileFolders({
    this.root = '/storage/emulated/0',
    DateTime Function()? clock,
    this.settleTime = const Duration(seconds: 30),
  }) : _clock = clock ?? DateTime.now;

  final String root;
  final DateTime Function() _clock;

  /// A file changed more recently than this may still be written: a later run takes it.
  final Duration settleTime;

  static const _temporary = {
    '.crdownload',
    '.part',
    '.partial',
    '.download',
    '.tmp',
    '.temp',
  };
  static const _videos = {
    '.mp4',
    '.m4v',
    '.mov',
    '.mkv',
    '.webm',
    '.avi',
    '.3gp',
    '.mpg',
    '.mpeg',
    '.ts',
  };

  static const _whatsApp =
      'Android/media/com.whatsapp/WhatsApp/Media/WhatsApp Documents';

  /// The private data of the other apps, which Android closes to everyone.
  bool _closed(String path) =>
      p.equals(path, p.join(root, 'Android', 'data')) ||
      p.equals(path, p.join(root, 'Android', 'obb'));

  bool _hidden(String path) => p.basename(path).startsWith('.');

  Future<List<FileSystemEntity>> _list(String path) async {
    try {
      final out = await Directory(path).list(followLinks: false).toList();
      return out
        ..sort((a, b) => a.path.toLowerCase().compareTo(b.path.toLowerCase()));
    } on FileSystemException {
      return const []; // gone, or not readable
    }
  }

  /// The visible folders directly in [path], by name.
  Future<List<String>> folders(String path) async => [
    for (final e in await _list(path))
      if (e is Directory && !_hidden(e.path) && !_closed(e.path)) e.path,
  ];

  /// Folders worth offering that are buried deep in the storage.
  Future<List<String>> suggestions() async {
    final path = p.joinAll([root, ..._whatsApp.split('/')]);
    return [if (await Directory(path).exists()) path];
  }

  /// Every file below [folder], without the hidden, temporary and just written ones.
  Stream<MediaAsset> files(
    String folder, {
    required bool includeVideos,
  }) async* {
    final todo = [folder];
    while (todo.isNotEmpty) {
      for (final e in await _list(todo.removeLast())) {
        if (_hidden(e.path)) continue;
        if (e is Directory) {
          if (!_closed(e.path)) todo.add(e.path);
          continue;
        }
        if (e is! File) continue;
        final ext = p.extension(e.path).toLowerCase();
        final video = _videos.contains(ext);
        if (_temporary.contains(ext) || (video && !includeVideos)) continue;
        final stat = await e.stat();
        if (stat.type != FileSystemEntityType.file) continue;
        final age = _clock().difference(stat.modified);
        if (!age.isNegative && age < settleTime) continue;
        yield MediaAsset(
          id: '$_filePrefix${e.path}',
          title: p.basename(e.path),
          isVideo: video,
          mtime: stat.modified.millisecondsSinceEpoch ~/ 1000,
          localPath: e.path,
        );
      }
    }
  }

  Future<File?> file(String assetId) async {
    final f = File(assetId.substring(_filePrefix.length));
    return await f.exists() ? f : null;
  }
}
