/// What a pairing QR code (or the manual entry form) carries: the instance and a one-time code.
class PairingLink {
  const PairingLink({required this.baseUrl, required this.code});

  /// Instance base URL, normalised: no trailing slash, no query, no fragment.
  final Uri baseUrl;

  /// One-time pairing code (unpadded base32, 128 bits on the server side).
  final String code;

  String get host =>
      baseUrl.hasPort ? '${baseUrl.host}:${baseUrl.port}' : baseUrl.host;

  /// Parses `edrive://pair?u=<urlencoded base URL>&c=<code>`. Returns null for anything else.
  static PairingLink? tryParseQr(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null || uri.scheme != 'edrive' || uri.host != 'pair') {
      return null;
    }
    final u = uri.queryParameters['u'];
    final c = uri.queryParameters['c'];
    if (u == null || c == null) return null;
    final base = parseBaseUrl(u);
    final code = normaliseCode(c);
    if (base == null || code == null) return null;
    return PairingLink(baseUrl: base, code: code);
  }

  /// Manual entry: the address typed by hand and the code shown under the QR code in the web UI.
  static PairingLink? tryParseManual(String address, String code) {
    final base = parseBaseUrl(address, guessScheme: true);
    final normalised = normaliseCode(code);
    if (base == null || normalised == null) return null;
    return PairingLink(baseUrl: base, code: normalised);
  }

  /// A http(s) URL with a host. Userinfo, query and fragment are refused or dropped. With [guessScheme], a bare
  /// `host[:port]` gets `http://` when it looks like a LAN address (IP, `localhost`, a name without a dot, `.local`,
  /// `.lan`, `.home.arpa`, `.internal`) and `https://` otherwise.
  static Uri? parseBaseUrl(String raw, {bool guessScheme = false}) {
    var s = raw.trim();
    if (s.isEmpty || s.length > 2048) return null;
    if (!s.contains('://')) {
      if (!guessScheme) return null;
      s = '${_looksLocal(s) ? 'http' : 'https'}://$s';
    }
    final uri = Uri.tryParse(s);
    if (uri == null) return null;
    if (uri.scheme != 'http' && uri.scheme != 'https') return null;
    if (uri.host.isEmpty || uri.userInfo.isNotEmpty) return null;
    final path = uri.path.endsWith('/')
        ? uri.path.substring(0, uri.path.length - 1)
        : uri.path;
    return Uri(
      scheme: uri.scheme,
      host: uri.host,
      port: uri.hasPort ? uri.port : null,
      path: path,
    );
  }

  static bool _looksLocal(String address) {
    final host = address.split('/').first.split(':').first.toLowerCase();
    if (host.isEmpty) return false;
    if (RegExp(r'^\d{1,3}(\.\d{1,3}){3}$').hasMatch(host)) return true;
    if (host == 'localhost' || !host.contains('.')) return true;
    return const [
      '.local',
      '.lan',
      '.home.arpa',
      '.internal',
    ].any(host.endsWith);
  }

  /// Uppercases and strips spaces and dashes (the code may be typed in groups); null unless it is plausible base32.
  static String? normaliseCode(String raw) {
    final code = raw.replaceAll(RegExp(r'[\s-]'), '').toUpperCase();
    if (code.length < 16 || code.length > 64) return null;
    if (!RegExp(r'^[A-Z2-7]+$').hasMatch(code)) return null;
    return code;
  }

  @override
  String toString() => 'PairingLink($baseUrl)'; // never print the code
}
