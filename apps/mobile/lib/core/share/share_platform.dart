import 'dart:io';

import 'package:flutter/services.dart';

import 'share_models.dart';
import 'share_name.dart';

/// One share, as the share sheet delivered it.
class IncomingShare {
  const IncomingShare(this.files, {this.refused = 0});

  final List<IncomingFile> files;

  /// Entries that were not accepted (not a `content://` URI of another app).
  final int refused;
}

/// Why a shared file could not be copied into the app.
enum CopyFailure { noSpace, cancelled, unreadable }

class CopyException implements Exception {
  const CopyException(this.failure);

  final CopyFailure failure;
}

/// The phone side of sharing to the app, implemented in `MainActivity.kt`.
abstract interface class SharePlatform {
  /// Called when a share arrives while the app is open.
  set onShare(void Function()? callback);

  /// The share not taken yet, or null. Taking it twice gives null.
  Future<IncomingShare?> take();

  /// Directory of the private copies.
  Future<Directory> directory();
  Future<int> freeSpace();

  /// Streams the shared file into [directory] under the name [id]. Returns its size. Throws [CopyException].
  Future<int> copy(String uri, String id);
  Future<void> cancelCopy();

  /// The share is dealt with: it must not come back. [leave] returns to the app the user was sharing from.
  Future<void> finish({required bool leave});
}

class ChannelSharePlatform implements SharePlatform {
  ChannelSharePlatform([
    this._channel = const MethodChannel('io.github.madagaga.edrive/share'),
  ]);

  final MethodChannel _channel;

  @override
  set onShare(void Function()? callback) {
    _channel.setMethodCallHandler(
      callback == null
          ? null
          : (call) async {
              if (call.method == 'received') callback();
            },
    );
  }

  @override
  Future<IncomingShare?> take() async {
    final Map<Object?, Object?>? raw;
    try {
      raw = await _channel.invokeMapMethod<Object?, Object?>('take');
    } on MissingPluginException {
      return null;
    }
    return raw == null ? null : parseShare(raw, DateTime.now());
  }

  @override
  Future<Directory> directory() async =>
      Directory((await _channel.invokeMethod<String>('dir'))!);

  @override
  Future<int> freeSpace() async =>
      (await _channel.invokeMethod<int>('freeSpace'))!;

  @override
  Future<int> copy(String uri, String id) async {
    try {
      return (await _channel.invokeMethod<int>('copy', {
        'uri': uri,
        'id': id,
      }))!;
    } on PlatformException catch (e) {
      throw CopyException(switch (e.code) {
        'no_space' => CopyFailure.noSpace,
        'cancelled' => CopyFailure.cancelled,
        _ => CopyFailure.unreadable,
      });
    }
  }

  @override
  Future<void> cancelCopy() => _channel.invokeMethod<void>('cancelCopy');

  @override
  Future<void> finish({required bool leave}) =>
      _channel.invokeMethod<void>('finish', {'leave': leave});
}

/// The answer of `take`, with the names made safe.
IncomingShare parseShare(Map<Object?, Object?> raw, DateTime now) {
  String two(int n) => n.toString().padLeft(2, '0');
  final stamp =
      '${now.year}${two(now.month)}${two(now.day)}-${two(now.hour)}${two(now.minute)}${two(now.second)}';
  final files = <IncomingFile>[];
  for (final (i, f)
      in ((raw['files'] as List?) ?? const []).cast<Map>().indexed) {
    final size = f['size'] as int?;
    final mime = f['mime'] as String?;
    files.add(
      IncomingFile(
        uri: f['uri'] as String,
        name: sanitizeFileName(
          f['name'] as String?,
          mime: mime,
          fallback: i == 0 ? 'shared-$stamp' : 'shared-$stamp-${i + 1}',
        ),
        size: size == null || size < 0 ? null : size,
        mime: mime,
      ),
    );
  }
  return IncomingShare(files, refused: (raw['refused'] as int?) ?? 0);
}
