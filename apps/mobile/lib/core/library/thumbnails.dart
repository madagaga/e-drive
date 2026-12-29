import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter/painting.dart';
import 'package:hashlib/hashlib.dart';

import '../api_client.dart';
import 'library_api.dart';
import 'models.dart';

/// Files on disk up to [maxBytes]; the least recently used go first. Survives restarts (recency is the file's
/// modification time).
class DiskCache {
  DiskCache(this._directory, {this.maxBytes = 150 * 1024 * 1024});

  final Future<Directory> Function() _directory;
  final int maxBytes;

  /// Name to size, least recently used first.
  final LinkedHashMap<String, int> _index = LinkedHashMap();
  int _total = 0;
  Directory? _dir;
  Future<void>? _opening;

  int get totalBytes => _total;

  /// Size of what is on disk.
  Future<int> size() async {
    await _open();
    return _total;
  }

  static String _name(String key) => md5.string(key).hex();

  Future<void> _open() => _opening ??= () async {
    final dir = await _directory();
    await dir.create(recursive: true);
    final files = <(String, int, DateTime)>[];
    await for (final e in dir.list()) {
      if (e is! File) continue;
      final name = e.uri.pathSegments.last;
      if (name.endsWith('.tmp')) {
        await e.delete();
        continue;
      }
      final stat = await e.stat();
      files.add((name, stat.size, stat.modified));
    }
    files.sort((a, b) => a.$3.compareTo(b.$3));
    for (final (name, size, _) in files) {
      _index[name] = size;
      _total += size;
    }
    _dir = dir;
  }();

  File _file(String name) => File('${_dir!.path}/$name');

  /// The cached file, or null.
  Future<File?> get(String key) async {
    await _open();
    final name = _name(key);
    final size = _index.remove(name);
    if (size == null) return null;
    final file = _file(name);
    if (!await file.exists()) {
      _total -= size;
      return null;
    }
    _index[name] = size;
    try {
      await file.setLastModified(DateTime.now());
    } catch (_) {
      // Only the order after a restart depends on it.
    }
    return file;
  }

  /// Removes everything (the phone was unpaired).
  Future<void> clear() async {
    final dir = await _directory();
    if (await dir.exists()) await dir.delete(recursive: true);
    _index.clear();
    _total = 0;
    _opening = null;
  }

  Future<File> put(String key, Uint8List bytes) async {
    await _open();
    final name = _name(key);
    final tmp = _file('$name.tmp');
    await tmp.writeAsBytes(bytes);
    final file = await tmp.rename(_file(name).path);
    _total -= _index.remove(name) ?? 0;
    _index[name] = bytes.length;
    _total += bytes.length;
    while (_total > maxBytes && _index.length > 1) {
      final oldest = _index.keys.first;
      _total -= _index.remove(oldest)!;
      try {
        await _file(oldest).delete();
      } catch (_) {
        // Already gone.
      }
    }
    return file;
  }
}

/// A thumbnail somebody waits for. [cancel] when the tile goes away: a request nobody waits for is dropped or aborted.
class ThumbHandle {
  ThumbHandle(this.future, [this._cancel]);

  /// The picture, or null when there is none (or it could not be had).
  final Future<ImageProvider?> future;
  final void Function()? _cancel;

  void cancel() => _cancel?.call();
}

abstract interface class ThumbnailSource {
  ThumbHandle request(FileItem item, {bool large = false});

  /// The picture if it is known to be on disk already, to avoid a flash of the placeholder.
  ImageProvider? peek(FileItem item, {bool large = false});

  /// Bytes the thumbnails take on the phone, and their removal.
  Future<int> cacheSize();
  Future<void> clearCache();

  void dispose();
}

class NoThumbnails implements ThumbnailSource {
  const NoThumbnails();

  @override
  ThumbHandle request(FileItem item, {bool large = false}) =>
      ThumbHandle(Future.value());

  @override
  ImageProvider? peek(FileItem item, {bool large = false}) => null;

  @override
  Future<int> cacheSize() async => 0;

  @override
  Future<void> clearCache() async {}

  @override
  void dispose() {}
}

class _Job {
  _Job(this.key, this.item, this.large);

  final String key;
  final FileItem item;
  final bool large;
  final CancelToken cancel = CancelToken();
  final List<Completer<File?>> waiters = [];
  int attempts = 0;
  bool running = false;
  Timer? retry;
}

/// Thumbnails from the instance through [DiskCache]: a few requests at a time, the latest asked first (those are the
/// tiles on screen), and "202 being generated" answers retried.
class ThumbnailLoader implements ThumbnailSource {
  ThumbnailLoader(
    this._api,
    this._cache, {
    this.concurrency = 4,
    this.maxAttempts = 8,
    this.retryScale = 1,
  });

  final LibraryApi _api;
  final DiskCache _cache;
  final int concurrency;
  final int maxAttempts;

  /// Multiplies the server's Retry-After (tests shorten it).
  final double retryScale;

  final Map<String, _Job> _jobs = {};
  final List<_Job> _queue = [];
  final Set<String> _none = {};
  final LinkedHashMap<String, File> _known = LinkedHashMap();
  int _running = 0;
  bool _disposed = false;

  static const _knownLimit = 2000;

  static String keyOf(FileItem item, bool large) => jsonEncode([
    item.key,
    item.thumbKey ?? item.date.millisecondsSinceEpoch,
    large,
  ]);

  @override
  Future<int> cacheSize() => _cache.size();

  @override
  Future<void> clearCache() async {
    _known.clear();
    _none.clear();
    await _cache.clear();
  }

  @override
  ImageProvider? peek(FileItem item, {bool large = false}) {
    final file = _known[keyOf(item, large)];
    return file == null ? null : FileImage(file);
  }

  @override
  ThumbHandle request(FileItem item, {bool large = false}) {
    final key = keyOf(item, large);
    final done = Completer<File?>();
    final future = done.future.then<ImageProvider?>(
      (file) => file == null ? null : FileImage(file),
    );
    if (_disposed || _none.contains(key)) {
      done.complete();
      return ThumbHandle(future);
    }
    var job = _jobs[key];
    if (job == null) {
      job = _jobs[key] = _Job(key, item, large);
      _start(job);
    } else if (_queue.remove(job)) {
      _queue.add(job);
    }
    job.waiters.add(done);
    return ThumbHandle(future, () => _cancel(job!, done));
  }

  Future<void> _start(_Job job) async {
    File? cached;
    try {
      cached = await _cache.get(job.key);
    } catch (_) {
      // An unusable cache only costs the request.
    }
    if (_jobs[job.key] != job) return;
    if (cached != null) return _finish(job, cached);
    _queue.add(job);
    _pump();
  }

  void _pump() {
    while (_running < concurrency && _queue.isNotEmpty) {
      _run(_queue.removeLast());
    }
  }

  Future<void> _run(_Job job) async {
    job.running = true;
    _running++;
    ThumbAnswer? answer;
    try {
      answer = await _api.thumbnail(
        job.item,
        large: job.large,
        cancel: job.cancel,
      );
      if (_jobs[job.key] == job) {
        switch (answer) {
          case ThumbBytes(:final bytes):
            _finish(job, await _cache.put(job.key, bytes));
          case ThumbPending(:final retryAfter):
            if (++job.attempts >= maxAttempts) {
              _finish(job, null);
            } else {
              job.retry = Timer(retryAfter * retryScale, () {
                job.retry = null;
                _queue.insert(0, job);
                _pump();
              });
            }
          case ThumbNone():
            _none.add(job.key);
            _finish(job, null);
        }
      }
    } on ApiFailure {
      if (_jobs[job.key] == job) _finish(job, null);
    } catch (_) {
      if (_jobs[job.key] == job) _finish(job, null);
    } finally {
      job.running = false;
      _running--;
      _pump();
    }
  }

  void _finish(_Job job, File? file) {
    _jobs.remove(job.key);
    if (file != null) {
      _known[job.key] = file;
      if (_known.length > _knownLimit) _known.remove(_known.keys.first);
    }
    for (final w in job.waiters) {
      w.complete(file);
    }
    job.waiters.clear();
  }

  void _cancel(_Job job, Completer<File?> waiter) {
    if (!job.waiters.remove(waiter)) return;
    waiter.complete();
    if (job.waiters.isNotEmpty) return;
    _jobs.remove(job.key);
    _queue.remove(job);
    job.retry?.cancel();
    if (job.running) job.cancel.cancel();
  }

  @override
  void dispose() {
    _disposed = true;
    for (final job in _jobs.values.toList()) {
      job.retry?.cancel();
      job.cancel.cancel();
      _finish(job, null);
    }
    _queue.clear();
  }
}
