import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';

import '../api_client.dart';
import 'backup_remote.dart';

/// The upload must start again from zero: the server forgot it, or the file changed under it.
class TransferRestart implements Exception {}

/// Whether a failed call is worth trying again later as it is: network down, server unreachable or overloaded.
bool isTransientFailure(ApiFailure f) => switch (f.kind) {
  ApiFailureKind.unauthorized => false,
  ApiFailureKind.network || ApiFailureKind.rateLimited => true,
  ApiFailureKind.server ||
  ApiFailureKind.notFound => f.statusCode == null || f.statusCode! >= 500,
};

/// One resumable tus upload, shared by the photo backup and the files shared with the app.
class TusTransfer {
  TusTransfer(this.remote, {this.chunkSize = 8 * 1024 * 1024});

  final BackupRemote remote;
  final int chunkSize;

  /// Sends [file], resuming at [resumeUrl] when the server still holds it. [save] persists the URL and the offset
  /// before the first chunk and after each one, so a killed run loses at most one chunk.
  ///
  /// Returns the path of the file on the server, when the answer gave it. Throws [TransferRestart] when the upload
  /// has to be done again from scratch ([restarted] on that second attempt), and [ApiFailure]s.
  Future<String?> send({
    required File file,
    required int size,
    required String hash,
    required String? resumeUrl,
    required Future<String> Function() create,
    required Future<void> Function(String url, int offset) save,
    bool restarted = false,
    void Function()? checkCancelled,
  }) async {
    var url = resumeUrl;
    var offset = 0;
    if (url != null) {
      final held = await remote.offset(url);
      if (held == null || held > size) {
        url = null;
      } else {
        offset = held;
      }
    }
    // The server forgets an upload once it is complete. A run killed between the last chunk and its answer would send
    // the file a second time: ask whether it is there first.
    if (url == null && (restarted || resumeUrl != null)) {
      final res = await remote.check([hash]);
      if (res.present.contains(hash.toLowerCase())) return null;
    }
    url ??= await create();
    await save(url, offset);

    String? finalPath;
    var resyncs = 0;
    final raf = await file.open();
    try {
      while (offset < size) {
        checkCancelled?.call();
        final n = math.min(chunkSize, size - offset);
        await raf.setPosition(offset);
        final Uint8List bytes = await raf.read(n);
        if (bytes.length != n) throw TransferRestart();
        try {
          final r = await remote.patch(url, offset, bytes);
          offset = r.offset;
          finalPath = r.finalPath ?? finalPath;
        } on ApiFailure catch (f) {
          // 409: the server's offset is not ours (a previous PATCH landed, or still holds the lock). Ask it.
          if (f.statusCode == 409 && resyncs++ < 3) {
            final held = await remote.offset(url);
            if (held == null) throw TransferRestart();
            offset = held;
            continue;
          }
          if (f.statusCode == 404 || f.statusCode == 410) {
            throw TransferRestart();
          }
          rethrow;
        }
        await save(url, offset);
      }
    } finally {
      await raf.close();
    }
    return finalPath;
  }
}
