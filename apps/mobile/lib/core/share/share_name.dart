import 'dart:convert';

/// The longest name kept, in UTF-8 bytes: the server allows 255, and adds " (n)" on a collision.
const maxNameBytes = 200;

const _extensions = {
  'image/jpeg': 'jpg',
  'image/png': 'png',
  'image/gif': 'gif',
  'image/webp': 'webp',
  'image/heic': 'heic',
  'video/mp4': 'mp4',
  'video/quicktime': 'mov',
  'video/webm': 'webm',
  'audio/mpeg': 'mp3',
  'audio/mp4': 'm4a',
  'audio/ogg': 'ogg',
  'application/pdf': 'pdf',
  'application/zip': 'zip',
  'text/plain': 'txt',
  'text/csv': 'csv',
};

/// A file name that is safe for the instance, from the display name another app gave: no path separators, no `..`, no
/// control or text-direction characters, no leading or trailing dots (which also avoids the reserved `.vault` and
/// temporary names), bounded, never empty. [fallback] (without extension) is used when nothing is left.
String sanitizeFileName(
  String? raw, {
  String? mime,
  String fallback = 'shared',
}) {
  var s = (raw ?? '')
      .replaceAll(
        RegExp(
          r'[\u0000-\u001f\u007f-\u009f\u200e\u200f\u202a-\u202e\u2066-\u2069]',
        ),
        '',
      )
      .replaceAll(RegExp(r'[\\/]'), '_')
      // Lone surrogates cannot be written as UTF-8.
      .runes
      .where((r) => r < 0xd800 || r > 0xdfff)
      .map(String.fromCharCode)
      .join()
      .replaceAll(RegExp(r'\.{2,}'), '.');
  s = _trim(s);
  if (s.isEmpty || RegExp(r'^_+$').hasMatch(s)) {
    final ext = _extensions[mime?.toLowerCase()];
    return ext == null ? fallback : '$fallback.$ext';
  }
  // DOS device names, which the server refuses.
  final base = s.split('.').first.trimRight().toUpperCase();
  if (RegExp(r'^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$').hasMatch(base)) {
    s = '_$s';
  }
  return _bounded(s);
}

String _trim(String s) =>
    s.replaceAll(RegExp(r'^[.\s]+'), '').replaceAll(RegExp(r'[.\s]+$'), '');

/// Shortens the part before the extension.
String _bounded(String s) {
  if (utf8.encode(s).length <= maxNameBytes) return s;
  final dot = s.lastIndexOf('.');
  var ext = dot > 0 ? s.substring(dot) : '';
  if (utf8.encode(ext).length > 20) ext = '';
  final room = maxNameBytes - utf8.encode(ext).length;
  final head = StringBuffer();
  var used = 0;
  for (final rune in s.substring(0, s.length - ext.length).runes) {
    final c = String.fromCharCode(rune);
    used += utf8.encode(c).length;
    if (used > room) break;
    head.write(c);
  }
  return '${_trim(head.toString())}$ext';
}
