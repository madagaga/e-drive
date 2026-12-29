import 'dart:io';

import 'package:flutter/services.dart';

/// The phone side of the browsing screens: saving a download where the user finds it, opening or sharing it, and the
/// cache directory. Implemented in `MainActivity.kt`; no storage permission is involved.
abstract interface class DeviceFiles {
  /// Directory the system may empty when it runs out of space.
  Future<Directory> cacheDirectory();

  /// Creates the destination (the Downloads folder from Android 10; a place the user picks before that) and returns
  /// its handle, or null when the user backed out.
  Future<String?> create(String name, String mime);
  Future<void> write(String handle, Uint8List bytes);

  /// Publishes the file and returns its content URI.
  Future<String> finish(String handle);

  /// Deletes a partial file.
  Future<void> abort(String handle);

  Future<bool> open(String uri, String mime);
  Future<bool> share(String uri, String mime);
}

class ChannelDeviceFiles implements DeviceFiles {
  ChannelDeviceFiles([
    this._channel = const MethodChannel('io.github.madagaga.edrive/files'),
  ]);

  final MethodChannel _channel;

  @override
  Future<Directory> cacheDirectory() async =>
      Directory((await _channel.invokeMethod<String>('cacheDir'))!);

  @override
  Future<String?> create(String name, String mime) =>
      _channel.invokeMethod<String>('create', {'name': name, 'mime': mime});

  @override
  Future<void> write(String handle, Uint8List bytes) =>
      _channel.invokeMethod<void>('write', {'handle': handle, 'bytes': bytes});

  @override
  Future<String> finish(String handle) async =>
      (await _channel.invokeMethod<String>('finish', {'handle': handle}))!;

  @override
  Future<void> abort(String handle) =>
      _channel.invokeMethod<void>('abort', {'handle': handle});

  @override
  Future<bool> open(String uri, String mime) async =>
      await _channel.invokeMethod<bool>('open', {'uri': uri, 'mime': mime}) ??
      false;

  @override
  Future<bool> share(String uri, String mime) async =>
      await _channel.invokeMethod<bool>('share', {'uri': uri, 'mime': mime}) ??
      false;
}
