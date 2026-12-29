import 'dart:io';

import 'package:permission_handler/permission_handler.dart';
import 'package:photo_manager/photo_manager.dart';

/// How much of the media library the app may read.
enum MediaAccess {
  none,

  /// Android 14 "selected photos": only what the user picked is visible.
  limited,
  full,
}

class MediaBucket {
  const MediaBucket({
    required this.id,
    required this.name,
    required this.count,
  });

  final String id;
  final String name;
  final int count;
}

class MediaAsset {
  const MediaAsset({
    required this.id,
    required this.title,
    required this.isVideo,
    required this.mtime,
    this.localPath,
  });

  final String id;
  final String title;
  final bool isVideo;

  /// Modification time, seconds since the epoch.
  final int mtime;
  final String? localPath;
}

/// The phone's media library, as the backup sees it.
abstract interface class MediaSource {
  /// With [ask], shows the system permission dialog when needed. The background worker never asks.
  Future<MediaAccess> access({bool ask = false});

  Future<void> openSystemSettings();

  /// Folders with at least one picture or video.
  Future<List<MediaBucket>> buckets({required bool includeVideos});

  /// Assets of a folder, newest first, one page after the other.
  Stream<MediaAsset> assets(String bucketId, {required bool includeVideos});

  /// The original bytes of an asset (never a re-encoded copy), or null when it is gone.
  Future<File?> file(String assetId, {String? localPath});
}

/// photo_manager on Android (MediaStore).
class PhotoManagerMediaSource implements MediaSource {
  static const _pageSize = 200;
  static const _primaryRoot = '/storage/emulated/0/';

  static const _option = PermissionRequestOption(
    // ACCESS_MEDIA_LOCATION keeps the GPS tags of the originals (Android redacts them otherwise).
    androidPermission: AndroidPermission(
      type: RequestType.common,
      mediaLocation: true,
    ),
  );

  @override
  Future<MediaAccess> access({bool ask = false}) async {
    if (ask) {
      final state = await PhotoManager.requestPermissionExtend(
        requestOption: _option,
      );
      if (state.isAuth) return MediaAccess.full;
      if (state.isLimited) return MediaAccess.limited;
      return MediaAccess.none;
    }
    // Only looks. photo_manager's request needs an Activity (it throws without one, as in the background worker),
    // while the status of the runtime permission does not.
    final s = await Permission.photos.status;
    if (s.isGranted) return MediaAccess.full;
    if (s.isLimited) return MediaAccess.limited;
    // Before Android 13 the photo permission does not exist (always denied): the storage permission covers it.
    // From Android 13 on, that one is always denied in turn.
    if (await Permission.storage.status.isGranted) return MediaAccess.full;
    return MediaAccess.none;
  }

  @override
  Future<void> openSystemSettings() => PhotoManager.openSetting();

  RequestType _type(bool includeVideos) =>
      includeVideos ? RequestType.common : RequestType.image;

  @override
  Future<List<MediaBucket>> buckets({required bool includeVideos}) async {
    final paths = await PhotoManager.getAssetPathList(
      hasAll: false,
      type: _type(includeVideos),
    );
    final out = <MediaBucket>[];
    for (final p in paths) {
      final n = await p.assetCountAsync;
      if (n > 0) out.add(MediaBucket(id: p.id, name: p.name, count: n));
    }
    out.sort((a, b) => b.count.compareTo(a.count));
    return out;
  }

  @override
  Stream<MediaAsset> assets(
    String bucketId, {
    required bool includeVideos,
  }) async* {
    final paths = await PhotoManager.getAssetPathList(
      hasAll: false,
      type: _type(includeVideos),
    );
    final path = paths.where((p) => p.id == bucketId).firstOrNull;
    if (path == null) return;
    for (var page = 0; ; page++) {
      final list = await path.getAssetListPaged(page: page, size: _pageSize);
      for (final a in list) {
        final title = a.title ?? await a.titleAsync;
        final rel = a.relativePath;
        yield MediaAsset(
          id: a.id,
          title: title,
          isVideo: a.type == AssetType.video,
          mtime: a.modifiedDateSecond ?? a.createDateSecond ?? 0,
          localPath: rel == null ? null : '$_primaryRoot$rel$title',
        );
      }
      if (list.length < _pageSize) break;
    }
  }

  @override
  Future<File?> file(String assetId, {String? localPath}) async {
    // Reading the file in place avoids the copy photo_manager makes into the cache on Android 10+; with
    // ACCESS_MEDIA_LOCATION granted the bytes are the unredacted original.
    if (localPath != null) {
      final f = File(localPath);
      try {
        if (await f.exists()) return f;
      } on FileSystemException {
        // Not readable directly (another volume, scoped storage): go through the library.
      }
    }
    final entity = await AssetEntity.fromId(assetId);
    return entity?.originFile;
  }
}
