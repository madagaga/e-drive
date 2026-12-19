import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';

import '../api_client.dart';
import 'backup_models.dart';
import 'backup_remote.dart';
import 'backup_settings.dart';
import 'backup_store.dart';
import 'file_hasher.dart';
import 'media_source.dart';

/// Why a run ended early, shown on the Uploads tab.
enum RunProblem {
  /// The server refused the token: the phone was revoked.
  revoked,

  /// The media permission is missing.
  noAccess,

  /// A folder is enabled but no space is chosen for it.
  noDestination,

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
  const RunSummary.notRun() : this(ran: false);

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

/// The next attempt must start the upload again (the server forgot it, or the file changed).
class _Restart implements Exception {}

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
  static const lastRunKey = 'last_run';

  /// A run that has not refreshed its lease for this long is considered dead.
  static const leaseTtl = Duration(minutes: 2);

  int get _now => _clock().millisecondsSinceEpoch;

  late BackupSettings _settings;
  final _ensured = <String>{};
  int _uploaded = 0, _duplicates = 0, _failed = 0;
  bool Function() _cancelled = () => false;
  int _stamp = 0;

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
    if (await isRunning(store, _clock())) return const RunSummary.notRun();
    _cancelled = isCancelled ?? () => false;
    _uploaded = _duplicates = _failed = 0;
    _ensured.clear();

    await store.setKv(leaseKey, '$_now');
    final beat = Timer.periodic(
      const Duration(seconds: 20),
      (_) => store.setKv(leaseKey, '$_now'),
    );
    RunProblem? problem;
    var incomplete = false;
    try {
      final access = await media.access();
      if (access == MediaAccess.none) {
        problem = RunProblem.noAccess;
      } else {
        problem = await _pipeline();
      }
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
    if (await _scan()) problem = RunProblem.noDestination;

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
    return problem;
  }

  bool _eligible(BackupEntry e) {
    final b = _settings.buckets[e.bucketId];
    if (b == null || !b.enabled) return false;
    if (e.isVideo && !_settings.includeVideos) return false;
    if (_settings.destinationFor(e.bucketId) == null) return false;
    return e.status != FileStatus.failed || e.attempts < maxAttempts;
  }

  /// Registers the files of the selected folders. Returns true when a folder has no destination.
  Future<bool> _scan() async {
    var noDestination = false;
    final base = _now;
    for (final MapEntry(key: bucketId, value: bucket)
        in _settings.enabledBuckets) {
      if (_settings.destinationFor(bucketId) == null) {
        noDestination = true;
        continue;
      }
      await for (final a in media.assets(
        bucketId,
        includeVideos: _settings.includeVideos,
      )) {
        _checkCancelled();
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
            updatedAt: base + _stamp++,
          ),
        );
      }
    }
    return noDestination;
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
      } else if (e.status == FileStatus.hashed) {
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

  /// hashed -> duplicate / queued. Returns what must be uploaded.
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
        if (res.present.contains(e.hash!.toLowerCase())) {
          await store.put(_stamped(e, FileStatus.duplicate));
          _duplicates++;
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
    switch (f.kind) {
      case ApiFailureKind.unauthorized:
        return _Revoked();
      case ApiFailureKind.network:
      case ApiFailureKind.rateLimited:
        return _Offline();
      case ApiFailureKind.server:
      case ApiFailureKind.notFound:
        final code = f.statusCode;
        return (code == null || code >= 500) ? _Offline() : f;
    }
  }

  Future<void> _upload(BackupEntry entry) async {
    var e = entry;
    if (await store.hasHashStored(e.hash!, exceptAssetId: e.assetId)) {
      await store.put(_stamped(e, FileStatus.duplicate));
      _duplicates++;
      return;
    }
    final dest = _settings.destinationFor(e.bucketId);
    if (dest == null) return;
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
        e = await _transfer(e, file, dest);
        return;
      } on _Restart {
        e = e.copyWith(clearUpload: true);
        await store.put(e);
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
    Destination dest,
  ) async {
    final key = '${dest.spaceId}|${dest.path}';
    if (_ensured.add(key)) {
      try {
        await remote.ensureFolder(dest.spaceId, dest.path);
      } catch (_) {
        _ensured.remove(key);
        rethrow;
      }
    }

    var url = e.uploadUrl;
    var offset = 0;
    if (url != null) {
      final held = await remote.offset(url);
      if (held == null || held > e.size) {
        url = null;
      } else {
        offset = held;
      }
    }
    url ??= await remote.createUpload(
      spaceId: dest.spaceId,
      parentPath: dest.path,
      filename: e.title,
      size: e.size,
    );

    var cur = _stamped(
      e,
      FileStatus.uploading,
      error: null,
    ).copyWith(uploadUrl: url, offset: offset);
    await store.put(cur);

    String? finalPath;
    var resyncs = 0;
    final raf = await file.open();
    try {
      while (offset < e.size) {
        _checkCancelled();
        final n = math.min(chunkSize, e.size - offset);
        await raf.setPosition(offset);
        final Uint8List bytes = await raf.read(n);
        if (bytes.length != n) throw _Restart();
        try {
          final r = await remote.patch(url, offset, bytes);
          offset = r.offset;
          finalPath = r.finalPath ?? finalPath;
        } on ApiFailure catch (f) {
          // 409: the server's offset is not ours (a previous PATCH landed, or still holds the lock). Ask it.
          if (f.statusCode == 409 && resyncs++ < 3) {
            final held = await remote.offset(url);
            if (held == null) throw _Restart();
            offset = held;
            continue;
          }
          if (f.statusCode == 404 || f.statusCode == 410) throw _Restart();
          rethrow;
        }
        cur = cur.copyWith(offset: offset, updatedAt: _now);
        await store.put(cur);
      }
    } finally {
      await raf.close();
    }
    final done = _stamped(
      cur.copyWith(clearUpload: true),
      FileStatus.done,
      remotePath: finalPath,
    );
    await store.put(done);
    _uploaded++;
    return done;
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
    final done = _uploaded + _duplicates;
    cb(EngineProgress(done: done, total: done + waiting, current: current));
  }
}
