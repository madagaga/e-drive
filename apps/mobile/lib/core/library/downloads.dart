import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';

import 'device_files.dart';
import 'library_api.dart';
import 'models.dart';

enum DownloadState { waiting, running, done, failed }

class Download {
  Download(this.item);

  final FileItem item;
  DownloadState state = DownloadState.waiting;
  int received = 0;
  int? total;

  /// Content URI once [DownloadState.done].
  String? uri;
  final CancelToken _cancel = CancelToken();

  double? get fraction {
    final t = total;
    return t == null || t <= 0 ? null : (received / t).clamp(0.0, 1.0);
  }

  String get mime => item.mime ?? mimeOfName(item.name);
}

String mimeOfName(String name) {
  final dot = name.lastIndexOf('.');
  final ext = dot < 0 ? '' : name.substring(dot + 1).toLowerCase();
  return const {
        'jpg': 'image/jpeg',
        'jpeg': 'image/jpeg',
        'png': 'image/png',
        'gif': 'image/gif',
        'webp': 'image/webp',
        'heic': 'image/heic',
        'mp4': 'video/mp4',
        'mov': 'video/quicktime',
        'mkv': 'video/x-matroska',
        'webm': 'video/webm',
        'pdf': 'application/pdf',
        'txt': 'text/plain',
        'csv': 'text/csv',
        'mp3': 'audio/mpeg',
        'm4a': 'audio/mp4',
        'flac': 'audio/flac',
        'zip': 'application/zip',
        'doc': 'application/msword',
        'docx':
            'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'xls': 'application/vnd.ms-excel',
        'xlsx':
            'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'odt': 'application/vnd.oasis.opendocument.text',
        'apk': 'application/vnd.android.package-archive',
      }[ext] ??
      'application/octet-stream';
}

/// Downloads one file at a time, streamed from the instance to the phone's storage in small pieces.
class DownloadManager extends ChangeNotifier {
  DownloadManager(this._api, this._files, {this.chunkSize = 256 * 1024});

  final LibraryApi _api;
  final DeviceFiles _files;
  final int chunkSize;

  final List<Download> _list = [];
  bool _pumping = false;
  bool _disposed = false;
  DateTime _notified = DateTime.fromMillisecondsSinceEpoch(0);

  /// Waiting, running and finished ones, oldest first.
  List<Download> get downloads => List.unmodifiable(_list);

  void start(FileItem item) {
    final again = _list.any(
      (d) =>
          d.item.key == item.key &&
          (d.state == DownloadState.waiting ||
              d.state == DownloadState.running),
    );
    if (again) return;
    _list.removeWhere((d) => d.item.key == item.key);
    _list.add(Download(item));
    _notify();
    unawaited(_pump());
  }

  /// Cancels a waiting or running download, or forgets a finished one.
  void remove(Download d) {
    d._cancel.cancel();
    _list.remove(d);
    _notify();
  }

  void retry(Download d) {
    _list.remove(d);
    start(d.item);
  }

  Future<bool> open(Download d) => _files.open(d.uri!, d.mime);
  Future<bool> share(Download d) => _files.share(d.uri!, d.mime);

  Future<void> _pump() async {
    if (_pumping) return;
    _pumping = true;
    try {
      while (true) {
        final next = _list
            .where((d) => d.state == DownloadState.waiting)
            .firstOrNull;
        if (next == null) break;
        await _run(next);
      }
    } finally {
      _pumping = false;
    }
  }

  Future<void> _run(Download d) async {
    d.state = DownloadState.running;
    _notify();
    String? handle;
    try {
      handle = await _files.create(d.item.name, d.mime);
      if (handle == null || d._cancel.isCancelled) {
        if (handle != null) await _files.abort(handle);
        _list.remove(d);
        _notify();
        return;
      }
      final stream = await _api.download(d.item, d._cancel);
      d.total = stream.length ?? d.item.size;
      final buffer = BytesBuilder(copy: false);
      // `await for` holds the response back while the phone writes.
      await for (final chunk in stream.chunks) {
        if (d._cancel.isCancelled) break;
        buffer.add(chunk);
        d.received += chunk.length;
        if (buffer.length >= chunkSize) {
          await _files.write(handle, buffer.takeBytes());
        }
        final now = DateTime.now();
        if (now.difference(_notified) > const Duration(milliseconds: 200)) {
          _notify();
        }
      }
      if (d._cancel.isCancelled) {
        await _files.abort(handle);
        return;
      }
      final expected = stream.length;
      if (expected != null && d.received != expected) {
        throw StateError('truncated download');
      }
      if (buffer.isNotEmpty) await _files.write(handle, buffer.takeBytes());
      d.uri = await _files.finish(handle);
      d.state = DownloadState.done;
    } catch (_) {
      if (handle != null) {
        try {
          await _files.abort(handle);
        } catch (_) {
          // Nothing more can be done about the partial file.
        }
      }
      d.state = DownloadState.failed;
    }
    _notify();
  }

  void _notify() {
    _notified = DateTime.now();
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    for (final d in _list) {
      if (d.state != DownloadState.done) d._cancel.cancel();
    }
    super.dispose();
  }
}
