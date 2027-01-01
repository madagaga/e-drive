import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import '../api_client.dart';
import 'backup_models.dart';
import 'backup_remote.dart';
import 'backup_scanner.dart';
import 'backup_settings.dart';
import 'backup_store.dart';
import 'file_folders.dart';
import 'file_hasher.dart';
import 'media_source.dart';
import 'tus_transfer.dart';

/// Why a run ended early, shown on the Uploads tab.
enum RunProblem {
  /// The server refused the token: the phone was revoked.
  revoked,

  /// The media permission is missing.
  noAccess,

  /// The access to all files is missing, and a folder of files is selected.
  noFilesAccess,

  /// A folder is enabled but no space is chosen for it.
  noDestination,

  /// The receiving folder ("To sort") is off or its space is not available: its files wait.
  toSortClosed,

  /// Network down, server unreachable or overloaded: the next run continues.
  offline,
}

class RunSummary {
  const RunSummary({
    this.uploaded = 0,
    this.duplicates = 0,
    this.failed = 0,
    this.problem,
    this.ran = true,
    this.incomplete = false,
  });

  /// The run did not start: backup off, or another run holds the lease.
  /// With [busy] it must be tried again: the holder may be a run the system has just killed.
  const RunSummary.notRun({bool busy = false})
    : this(ran: false, incomplete: busy);

  final int uploaded;
  final int duplicates;
  final int failed;
  final RunProblem? problem;
  final bool ran;

  /// Work is left that the next run should pick up soon (interrupted, offline). Failed files do not count: they wait
  /// for the next scheduled run or for the user.
  final bool incomplete;
}

class EngineProgress {
  const EngineProgress({required this.done, required this.total, this.current});

  /// Files handled in this run.
  final int done;

  /// Handled files plus the ones still waiting.
  final int total;
  final String? current;
}

class _Revoked implements Exception {}

class _Offline implements Exception {}

class _Cancelled implements Exception {}

class _ToSortClosed implements Exception {}

/// Scan the selected folders, hash what is new, ask the server what it already has, upload the rest with tus.
///
/// Everything it learns is written to the [BackupStore] as it goes (the tus URL and offset after each chunk), so a run
/// killed at any point loses at most one chunk. It runs in the WorkManager isolate; there is nothing in it about
/// Android, the platform bits are [MediaSource] and [BackupRemote].
class BackupEngine {
  BackupEngine({
    required this.store,
    required this.media,
    required this.remote,
    FileHasher? hasher,
    this.chunkSize = 8 * 1024 * 1024,
    this.maxAttempts = 5,
    this.batchSize = 50,
    this.onProgress,
    DateTime Function()? clock,
  }) : hasher = hasher ?? blake3OfFile,
       _clock = clock ?? DateTime.now;

  final BackupStore store;
  final MediaSource media;
  final BackupRemote remote;
  final FileHasher hasher;
  final int chunkSize;

  /// A file that failed this many times is left alone until the user retries.
  final int maxAttempts;
  final int batchSize;
  final void Function(EngineProgress)? onProgress;
  final DateTime Function() _clock;

  static const leaseKey = 'lease';

  /// When the files already handled were last all compared with the server again.
  static const recheckKey = 'rechecked_at';
  static const recheckEvery = Duration(hours: 24);
  static const lastRunKey = 'last_run';

  /// Asset id of the file being read and hashed right now (for the Uploads tab).
  static const currentKey = 'current';

  /// A run that has not refreshed its lease for this long is considered dead.
  static const leaseTtl = Duration(seconds: 45);

  int get _now => _clock().millisecondsSinceEpoch;

  late BackupSettings _settings;
  final _ensured = <String>{};
  int _uploaded = 0, _duplicates = 0, _deleted = 0, _failed = 0;
  bool Function() _cancelled = () => false;

  /// The instance refused a file for the receiving folder: no other one is tried in this run.
  bool _toSortClosed = false;

  /// What cannot be read in this run: its files wait (they would pass for gone).
  bool _noAccess = false, _noFilesAccess = false;

  /// Whether a run is in progress (in any isolate), judged by its lease.
  static Future<bool> isRunning(BackupStore store, DateTime now) async {
    final raw = await store.getKv(leaseKey);
    final at = int.tryParse(raw ?? '');
    return at != null &&
        now.millisecondsSinceEpoch - at < leaseTtl.inMilliseconds;
  }

  Future<RunSummary> run({bool Function()? isCancelled}) async {
    _settings = await BackupSettingsStore(store).load();
    if (!_settings.enabled) return const RunSummary.notRun();
    if (await isRunning(store, _clock())) {
      return const RunSummary.notRun(busy: true);
    }
    _cancelled = isCancelled ?? () => false;
    _uploaded = _duplicates = _deleted = _failed = 0;
    _ensured.clear();
    _toSortClosed = false;

    await store.setKv(leaseKey, '$_now');
    final beat = Timer.periodic(
      const Duration(seconds: 10),
      (_) => store.setKv(leaseKey, '$_now'),
    );
    RunProblem? problem;
    var incomplete = false;
    try {
      problem = await _pipeline();
      if (problem != RunProblem.offline) await _recheck();
    } on _Revoked {
      problem = RunProblem.revoked;
    } on _Offline {
      problem = RunProblem.offline;
      incomplete = true;
    } on _Cancelled {
      incomplete = true;
    } finally {
      beat.cancel();
      await store.setKv(leaseKey, null);
      await store.setKv(currentKey, null);
    }
    final summary = RunSummary(
      uploaded: _uploaded,
      duplicates: _duplicates,
      failed: _failed,
      problem: problem,
      incomplete: incomplete,
    );
    await store.setKv(
      lastRunKey,
      jsonEncode({
        'at': _now,
        'uploaded': _uploaded,
        'duplicates': _duplicates,
        'failed': _failed,
        'problem': problem?.name,
      }),
    );
    return summary;
  }

  Future<RunProblem?> _pipeline() async {
    RunProblem? problem;
    final scan = await BackupScanner(
      store: store,
      media: media,
      clock: _clock,
    ).scan(_settings, isCancelled: _cancelled);
    if (scan.noDestination) problem = RunProblem.noDestination;
    if (scan.noFilesAccess) problem = RunProblem.noFilesAccess;
    if (scan.noAccess) problem = RunProblem.noAccess;
    _noAccess = scan.noAccess;
    _noFilesAccess = scan.noFilesAccess;

    // What an earlier run left half-done first, then the new files in batches (hash, compare, upload), so uploads
    // start long before a big first scan is hashed.
    final left = await store.byStatus({
      FileStatus.hashed,
      FileStatus.uploading,
      FileStatus.queued,
      FileStatus.failed,
    });
    await _handle([
      for (final e in left)
        if (_eligible(e)) e,
    ]);

    while (true) {
      _checkCancelled();
      final fresh = [
        for (final e in await store.byStatus({
          FileStatus.discovered,
        }, limit: 1000))
          if (_eligible(e)) e,
      ];
      if (fresh.isEmpty) break;
      await _handle(fresh.take(batchSize).toList());
    }
    return _toSortClosed ? RunProblem.toSortClosed : problem;
  }

  /// Once a day, asks about the files already handled: the user may have deleted or restored their content on the
  /// instance. Nothing is queued or uploaded from here. A failed call leaves the pass to a later run.
  Future<void> _recheck() async {
    final last = int.tryParse(await store.getKv(recheckKey) ?? '');
    // A time in the future (the clock was set back) does not hold the pass off.
    if (last != null &&
        _now >= last &&
        _now - last < recheckEvery.inMilliseconds) {
      return;
    }
    var after = '';
    while (true) {
      _checkCancelled();
      final page = await store.hashedPage(
        {FileStatus.done, FileStatus.duplicate, FileStatus.deleted},
        after: after,
        limit: 1000,
      );
      if (page.isEmpty) break;
      after = page.last.assetId;
      final CheckResult res;
      try {
        res = await remote.check([for (final e in page) e.hash!]);
      } on ApiFailure catch (f) {
        if (f.kind == ApiFailureKind.unauthorized) throw _Revoked();
        return;
      }
      for (final e in page) {
        final hash = e.hash!.toLowerCase();
        final FileStatus status;
        if (res.deleted.contains(hash)) {
          status = FileStatus.deleted;
        } else if (e.status == FileStatus.deleted &&
            res.present.contains(hash)) {
          status = FileStatus.duplicate;
        } else {
          continue;
        }
        if (status == e.status) continue;
        // The scan of the other isolate may have changed the row while the server answered.
        final cur = await store.entry(e.assetId);
        if (cur == null || cur.status != e.status || cur.hash != e.hash) {
          continue;
        }
        await store.put(_stamped(cur, status));
      }
    }
    await store.setKv(recheckKey, '$_now');
  }

  bool _eligible(BackupEntry e) {
    final b = _settings.buckets[e.bucketId];
    if (b == null || !b.enabled) return false;
    if (isFileFolder(e.bucketId) ? _noFilesAccess : _noAccess) return false;
    if (e.isVideo && !_settings.includeVideos) return false;
    final dest = _settings.destinationFor(e.bucketId);
    if (dest == null || (dest.isToSort && _toSortClosed)) return false;
    return e.status != FileStatus.failed || e.attempts < maxAttempts;
  }

  void _checkCancelled() {
    if (_cancelled()) throw _Cancelled();
  }

  /// Hash, compare and upload a list of entries (any status before `done`).
  Future<void> _handle(List<BackupEntry> list) async {
    if (list.isEmpty) return;
    final toCheck = <BackupEntry>[];
    final ready = <BackupEntry>[];
    for (final e in list) {
      _checkCancelled();
      if (e.hash == null) {
        // Discovered, or failed before it could be hashed.
        final hashed = await _hash(e);
        if (hashed != null) toCheck.add(hashed);
      } else if (e.uploadUrl == null) {
        // Nothing was sent yet: the content may have reached the instance, or been deleted there, since.
        toCheck.add(e);
      } else {
        ready.add(e);
      }
    }
    ready.addAll(await _compare(toCheck));
    for (final e in ready) {
      _checkCancelled();
      await _upload(e);
      await _report(e.title);
    }
  }

  /// discovered -> hashed (or skipped / failed).
  Future<BackupEntry?> _hash(BackupEntry e) async {
    await store.setKv(currentKey, e.assetId);
    final file = await _open(e);
    if (file == null) {
      await store.put(_stamped(e, FileStatus.skipped, error: 'missing'));
      return null;
    }
    try {
      final size = await file.length();
      if (size == 0) {
        await store.put(_stamped(e, FileStatus.skipped, error: 'empty'));
        return null;
      }
      // The row is the hash cache: a hash computed for this size and mtime is kept.
      final h = (e.hash != null && e.size == size)
          ? e.hash!
          : await hasher(file.path);
      final out = _stamped(e, FileStatus.hashed, size: size, hash: h);
      await store.put(out);
      return out;
    } on FileSystemException catch (err) {
      await store.put(
        _stamped(
          e,
          FileStatus.failed,
          error: err.message,
          attempts: e.attempts + 1,
        ),
      );
      _failed++;
      return null;
    }
  }

  /// hashed -> duplicate / deleted / queued. Returns what must be uploaded.
  Future<List<BackupEntry>> _compare(List<BackupEntry> hashed) async {
    final out = <BackupEntry>[];
    if (hashed.isEmpty) return out;
    final pending = <BackupEntry>[];
    for (final e in hashed) {
      if (await store.hasHashStored(e.hash!, exceptAssetId: e.assetId)) {
        await store.put(_stamped(e, FileStatus.duplicate));
        _duplicates++;
      } else {
        pending.add(e);
      }
    }
    for (var i = 0; i < pending.length; i += 1000) {
      _checkCancelled();
      final part = pending.sublist(i, math.min(i + 1000, pending.length));
      final CheckResult res;
      try {
        res = await remote.check([for (final e in part) e.hash!]);
      } on ApiFailure catch (f) {
        throw _classify(f);
      }
      for (final e in part) {
        final hash = e.hash!.toLowerCase();
        if (res.present.contains(hash)) {
          await store.put(_stamped(e, FileStatus.duplicate));
          _duplicates++;
        } else if (res.deleted.contains(hash)) {
          await store.put(_stamped(e, FileStatus.deleted));
          _deleted++;
        } else {
          final q = _stamped(e, FileStatus.queued);
          await store.put(q);
          out.add(q);
        }
      }
    }
    return out;
  }

  Future<File?> _open(BackupEntry e) =>
      media.file(e.assetId, localPath: e.localPath);

  BackupEntry _stamped(
    BackupEntry e,
    FileStatus status, {
    int? size,
    String? hash,
    String? error,
    int? attempts,
    String? remotePath,
  }) => e.copyWith(
    status: status,
    size: size,
    hash: hash,
    error: error,
    clearError: error == null,
    attempts: attempts,
    remotePath: remotePath,
    updatedAt: _now,
  );

  /// Maps a failed call to what the run does about it: stop (revoked, or the server/network is not usable) or let the
  /// caller fail the file (returns null).
  Exception _classify(ApiFailure f) {
    if (f.kind == ApiFailureKind.unauthorized) return _Revoked();
    return isTransientFailure(f) ? _Offline() : f;
  }

  Future<void> _upload(BackupEntry entry) async {
    var e = entry;
    if (await store.hasHashStored(e.hash!, exceptAssetId: e.assetId)) {
      await store.put(_stamped(e, FileStatus.duplicate));
      _duplicates++;
      return;
    }
    final dest = _settings.destinationOf(e);
    if (dest == null || (dest.isToSort && _toSortClosed)) return;
    final file = await _open(e);
    if (file == null) {
      await store.put(_stamped(e, FileStatus.skipped, error: 'missing'));
      return;
    }
    if (await file.length() != e.size) {
      // Changed since it was hashed: hash it again from scratch.
      await store.put(
        e.copyWith(
          status: FileStatus.discovered,
          clearHash: true,
          clearUpload: true,
          updatedAt: _now,
        ),
      );
      return;
    }
    for (var attempt = 0; attempt < 2; attempt++) {
      try {
        e = await _transfer(e, file, dest, restarted: attempt > 0);
        return;
      } on TransferRestart {
        e = e.copyWith(clearUpload: true);
        await store.put(e);
      } on _ToSortClosed {
        // Not the fault of the file: it keeps its attempts and goes with a later run.
        _toSortClosed = true;
        await store.put(_stamped(e, FileStatus.queued));
        return;
      } on ApiFailure catch (f) {
        final c = _classify(f);
        if (c is _Offline) {
          // Keep the URL and the offset: the next run resumes.
          final cur = await store.entry(e.assetId) ?? e;
          await store.put(_stamped(cur, FileStatus.queued));
        }
        if (c is ApiFailure) {
          final cur = await store.entry(e.assetId) ?? e;
          await store.put(
            _stamped(
              cur.copyWith(clearUpload: true),
              FileStatus.failed,
              error: _describe(f),
              attempts: cur.attempts + 1,
            ),
          );
          _failed++;
          return;
        }
        throw c;
      } on FileSystemException catch (err) {
        final cur = await store.entry(e.assetId) ?? e;
        await store.put(
          _stamped(
            cur,
            FileStatus.failed,
            error: err.message,
            attempts: cur.attempts + 1,
          ),
        );
        _failed++;
        return;
      }
    }
    // Restarted twice: leave it for the next run.
    await store.put(_stamped(e, FileStatus.queued));
  }

  String _describe(ApiFailure f) => f.statusCode == null
      ? f.kind.name
      : 'HTTP ${f.statusCode}: ${f.kind.name}';

  Future<BackupEntry> _transfer(
    BackupEntry e,
    File file,
    Destination dest, {
    bool restarted = false,
  }) async {
    final key = '${dest.spaceId}|${dest.path}';
    if (!dest.isToSort && _ensured.add(key)) {
      try {
        await remote.ensureFolder(dest.spaceId!, dest.path!);
      } catch (_) {
        _ensured.remove(key);
        rethrow;
      }
    }

    var cur = e;
    final finalPath = await TusTransfer(remote, chunkSize: chunkSize).send(
      file: file,
      size: e.size,
      hash: e.hash!,
      resumeUrl: e.uploadUrl,
      restarted: restarted,
      checkCancelled: _checkCancelled,
      create: () => _create(e, dest),
      save: (url, offset) async {
        cur = _stamped(
          cur,
          FileStatus.uploading,
        ).copyWith(uploadUrl: url, offset: offset);
        await store.put(cur);
      },
    );
    final done = _stamped(
      cur.copyWith(clearUpload: true),
      FileStatus.done,
      remotePath: finalPath,
    );
    await store.put(done);
    _uploaded++;
    return done;
  }

  Future<String> _create(BackupEntry e, Destination dest) async {
    try {
      return await remote.createUpload(
        spaceId: dest.spaceId,
        parentPath: dest.path,
        filename: e.title,
        size: e.size,
      );
    } on ApiFailure catch (f) {
      // 409 can also be about this file only: ask the instance about the receiving folder itself.
      if (dest.isToSort && f.statusCode == 409 && !await remote.toSortReady()) {
        throw _ToSortClosed();
      }
      rethrow;
    }
  }

  Future<void> _report(String current) async {
    final cb = onProgress;
    if (cb == null) return;
    final counts = await store.counts();
    final waiting = [
      FileStatus.discovered,
      FileStatus.hashed,
      FileStatus.queued,
      FileStatus.uploading,
    ].fold<int>(0, (a, s) => a + (counts[s] ?? 0));
    final done = _uploaded + _duplicates + _deleted;
    cb(EngineProgress(done: done, total: done + waiting, current: current));
  }
}
