import 'backup_models.dart';
import 'backup_settings.dart';
import 'backup_store.dart';
import 'media_source.dart';

class ScanResult {
  const ScanResult({this.noDestination = false, this.found = 0});

  /// A selected folder has no destination space.
  final bool noDestination;

  /// New or changed files registered.
  final int found;
}

/// Registers the files of the selected folders in the store (metadata only, nothing is read or sent), so the queue
/// is known before any run: the engine does it at the start of a run, the Uploads tab when it is shown.
class BackupScanner {
  BackupScanner({
    required this.store,
    required this.media,
    DateTime Function()? clock,
  }) : _clock = clock ?? DateTime.now;

  final BackupStore store;
  final MediaSource media;
  final DateTime Function() _clock;

  Future<ScanResult> scan(
    BackupSettings settings, {
    bool Function()? isCancelled,
  }) async {
    var noDestination = false;
    var found = 0;
    var stamp = 0;
    final base = _clock().millisecondsSinceEpoch;
    if (await media.access() == MediaAccess.none) return const ScanResult();
    for (final MapEntry(key: bucketId, value: bucket)
        in settings.enabledBuckets) {
      if (settings.destinationFor(bucketId) == null) {
        noDestination = true;
        continue;
      }
      await for (final a in media.assets(
        bucketId,
        includeVideos: settings.includeVideos,
      )) {
        if (isCancelled != null && isCancelled()) {
          return ScanResult(found: found);
        }
        final known = await store.entry(a.id);
        if (known != null && known.mtime == a.mtime) continue;
        // New file, or changed since it was last seen: start over. updatedAt grows with the scan order (newest
        // first), which keeps the newest pictures at the head of the queue.
        await store.put(
          BackupEntry(
            assetId: a.id,
            bucketId: bucketId,
            bucketName: bucket.name,
            title: a.title,
            isVideo: a.isVideo,
            mtime: a.mtime,
            localPath: a.localPath,
            updatedAt: base + stamp++,
          ),
        );
        found++;
      }
    }
    return ScanResult(noDestination: noDestination, found: found);
  }
}
