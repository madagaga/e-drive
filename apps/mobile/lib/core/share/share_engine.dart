import 'dart:async';
import 'dart:io';

import '../api_client.dart';
import '../backup/backup_engine.dart';
import '../backup/backup_remote.dart';
import '../backup/file_hasher.dart';
import '../backup/tus_transfer.dart';
import 'share_models.dart';
import 'share_store.dart';

/// How far the run is, for the notification.
class ShareProgress {
  const ShareProgress({required this.done, required this.total});

  final int done;
  final int total;
}

class _Removed implements Exception {}

class _Stop implements Exception {
  _Stop(this.problem);
  final RunProblem problem;
}

/// Uploads the shared files waiting in the [ShareStore], with the same remote and tus transfer as the photo backup.
/// Everything is written as it goes, so a run killed at any point resumes. It runs in the WorkManager isolate.
class ShareEngine {
  ShareEngine({
    required this.store,
    required this.remote,
    FileHasher? hasher,
    this.chunkSize = 8 * 1024 * 1024,
    this.onProgress,
    DateTime Function()? clock,
  }) : hasher = hasher ?? blake3OfFile,
       _clock = clock ?? DateTime.now;

  final ShareStore store;
  final BackupRemote remote;
  final FileHasher hasher;
  final int chunkSize;
  final void Function(ShareProgress)? onProgress;
  final DateTime Function() _clock;

  static const leaseKey = 'lease';

  /// Finished items kept for the Uploads tab.
  static const keptFinished = 20;

  int get _now => _clock().millisecondsSinceEpoch;

  /// Whether a run is in progress (in any isolate), judged by its lease.
  static Future<bool> isRunning(ShareStore store, DateTime now) async {
    final at = int.tryParse(await store.getKv(leaseKey) ?? '');
    return at != null &&
        now.millisecondsSinceEpoch - at < BackupEngine.leaseTtl.inMilliseconds;
  }

  Future<RunSummary> run() async {
    if (await isRunning(store, _clock())) {
      return const RunSummary.notRun(busy: true);
    }
    await store.setKv(leaseKey, '$_now');
    final beat = Timer.periodic(
      const Duration(seconds: 10),
      (_) => store.setKv(leaseKey, '$_now'),
    );
    RunProblem? problem;
    var uploaded = 0, duplicates = 0, failed = 0;
    var left = false;
    try {
      final tried = <String>{};
      while (true) {
        // Read again each time: more may have been shared, or removed, meanwhile.
        final pending = [
          for (final i in await store.all())
            if (i.isPending && !tried.contains(i.id)) i,
        ];
        if (pending.isEmpty) break;
        onProgress?.call(
          ShareProgress(
            done: tried.length,
            total: tried.length + pending.length,
          ),
        );
        tried.add(pending.first.id);
        switch (await _process(pending.first)) {
          case ShareStatus.done:
            uploaded++;
          case ShareStatus.duplicate:
            duplicates++;
          case ShareStatus.failed:
            failed++;
          case ShareStatus.waiting || ShareStatus.uploading:
            left = true;
          case null:
            break;
        }
      }
      await _prune();
    } on _Stop catch (s) {
      problem = s.problem;
    } finally {
      beat.cancel();
      await store.setKv(leaseKey, null);
    }
    return RunSummary(
      uploaded: uploaded,
      duplicates: duplicates,
      failed: failed,
      problem: problem,
      incomplete: left || problem == RunProblem.offline,
    );
  }

  /// Null when the user removed the item meanwhile.
  Future<ShareStatus?> _process(ShareItem start) async {
    var item = start;

    Future<void> save(ShareItem next) async {
      item = next.copyWith(updatedAt: _now);
      if (!await store.update(item)) throw _Removed();
    }

    Future<ShareStatus> finish(ShareStatus status) async {
      await save(item.copyWith(status: status, clearUpload: true));
      await deleteCopy(item.path);
      return status;
    }

    Future<ShareStatus> fail(ShareFailure why) async {
      await save(
        item.copyWith(
          status: ShareStatus.failed,
          failure: why,
          clearUpload: true,
        ),
      );
      return ShareStatus.failed;
    }

    try {
      final file = File(item.path);
      try {
        if (!await file.exists() || await file.length() != item.size) {
          return await fail(ShareFailure.missing);
        }
        if (item.hash == null) {
          await save(item.copyWith(hash: await hasher(item.path)));
        }
        final hash = item.hash!;
        final check = await remote.check([hash]);
        if (check.present.contains(hash.toLowerCase())) {
          // With an upload under way, it is our own, completed just before the run was killed.
          return await finish(
            item.uploadUrl == null ? ShareStatus.duplicate : ShareStatus.done,
          );
        }
        for (var attempt = 0; attempt < 2; attempt++) {
          try {
            await TusTransfer(remote, chunkSize: chunkSize).send(
              file: file,
              size: item.size,
              hash: hash,
              resumeUrl: item.uploadUrl,
              restarted: attempt > 0,
              create: () => remote.createUpload(
                spaceId: item.destination.spaceId,
                parentPath: item.destination.path,
                filename: item.name,
                size: item.size,
              ),
              save: (url, offset) => save(
                item.copyWith(
                  status: ShareStatus.uploading,
                  uploadUrl: url,
                  offset: offset,
                ),
              ),
            );
            return await finish(ShareStatus.done);
          } on TransferRestart {
            await save(item.copyWith(clearUpload: true));
          }
        }
        // Restarted twice: leave it for the next run.
        await save(item.copyWith(status: ShareStatus.waiting));
        return ShareStatus.waiting;
      } on ApiFailure catch (f) {
        if (f.kind == ApiFailureKind.unauthorized) {
          throw _Stop(RunProblem.revoked);
        }
        if (isTransientFailure(f)) {
          // The URL and the offset stay: the next run resumes.
          await save(item.copyWith(status: ShareStatus.waiting));
          // No network: stop here. An error of the server on this file must not hold the others back.
          if (f.statusCode == null || f.kind == ApiFailureKind.rateLimited) {
            throw _Stop(RunProblem.offline);
          }
          return ShareStatus.waiting;
        }
        return await fail(switch (f.statusCode) {
          404 || 409 => ShareFailure.destination,
          413 => ShareFailure.tooLarge,
          _ => ShareFailure.rejected,
        });
      } on FileSystemException {
        return await fail(ShareFailure.missing);
      }
    } on _Removed {
      await deleteCopy(item.path);
      return null;
    }
  }

  Future<void> _prune() async {
    final finished = [
      for (final i in await store.all())
        if (!i.isOpen) i,
    ];
    for (var i = 0; i < finished.length - keptFinished; i++) {
      await store.remove(finished[i].id);
    }
  }
}

/// Deletes a private copy; one already gone is fine.
Future<void> deleteCopy(String path) async {
  try {
    // Synchronous: unlinking one private file costs nothing.
    File(path).deleteSync();
  } on FileSystemException {
    // Already deleted, or the purge at the next start removes it.
  }
}
