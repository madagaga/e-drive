import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// What the phone keeps once it is paired.
class Credentials {
  const Credentials({
    required this.baseUrl,
    required this.token,
    required this.deviceId,
  });

  /// The instance, without a trailing slash (`https://drive.example.org`, `http://192.168.1.20:8080`).
  final Uri baseUrl;

  /// Device token (`edv_...`), sent as a bearer. Never logged, never shown.
  final String token;
  final String deviceId;

  String get host =>
      baseUrl.hasPort ? '${baseUrl.host}:${baseUrl.port}' : baseUrl.host;

  @override
  bool operator ==(Object other) =>
      other is Credentials &&
      other.baseUrl == baseUrl &&
      other.token == token &&
      other.deviceId == deviceId;

  @override
  int get hashCode => Object.hash(baseUrl, token, deviceId);
}

abstract interface class CredentialsStore {
  Future<Credentials?> read();
  Future<void> write(Credentials credentials);
  Future<void> clear();
}

/// Android Keystore backed storage (flutter_secure_storage encrypts the values with a Keystore key).
class SecureCredentialsStore implements CredentialsStore {
  SecureCredentialsStore([FlutterSecureStorage? storage])
    : _storage = storage ?? const FlutterSecureStorage();

  final FlutterSecureStorage _storage;

  static const _kBaseUrl = 'instance_url';
  static const _kToken = 'device_token';
  static const _kDeviceId = 'device_id';

  @override
  Future<Credentials?> read() async {
    final String? url, token, id;
    try {
      url = await _storage.read(key: _kBaseUrl);
      token = await _storage.read(key: _kToken);
      id = await _storage.read(key: _kDeviceId);
    } catch (_) {
      // The stored values cannot be decrypted (the Keystore key is gone: reinstall under another signing key, restored
      // data). They are useless: forget them and behave as unpaired rather than failing every start and every run.
      try {
        await _storage.deleteAll();
      } catch (_) {}
      return null;
    }
    if (url == null || token == null || id == null) return null;
    final uri = Uri.tryParse(url);
    if (uri == null || !uri.hasAuthority) return null;
    return Credentials(baseUrl: uri, token: token, deviceId: id);
  }

  @override
  Future<void> write(Credentials c) async {
    await _storage.write(key: _kBaseUrl, value: c.baseUrl.toString());
    await _storage.write(key: _kToken, value: c.token);
    await _storage.write(key: _kDeviceId, value: c.deviceId);
  }

  @override
  Future<void> clear() => _storage.deleteAll();
}

/// In memory, for tests.
class MemoryCredentialsStore implements CredentialsStore {
  MemoryCredentialsStore([this.value]);

  Credentials? value;

  @override
  Future<Credentials?> read() async => value;

  @override
  Future<void> write(Credentials credentials) async => value = credentials;

  @override
  Future<void> clear() async => value = null;
}
