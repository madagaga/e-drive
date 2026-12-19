import 'dart:io';
import 'dart:isolate';

import 'package:hashlib/hashlib.dart';

/// BLAKE3-256 of a file's content, as 64 lowercase hex characters.
typedef FileHasher = Future<String> Function(String path);

/// Streams the file through BLAKE3 (pure Dart, no native library) in a short-lived isolate so the UI isolate stays
/// responsive. Memory use is a few buffers whatever the file size.
Future<String> blake3OfFile(String path) =>
    Isolate.run(() => blake3OfFileSync(path));

/// The same, on the calling isolate.
Future<String> blake3OfFileSync(String path) async {
  final sink = blake3.createSink();
  await for (final chunk in File(path).openRead()) {
    sink.add(chunk);
  }
  return sink.digest().hex();
}
