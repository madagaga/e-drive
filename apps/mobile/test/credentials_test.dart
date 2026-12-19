import 'package:edrive/core/credentials.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';

/// A storage whose values cannot be decrypted (the Keystore key is gone).
class _UndecryptableStorage extends FlutterSecureStorage {
  _UndecryptableStorage();

  bool wiped = false;

  @override
  Future<String?> read({
    required String key,
    AppleOptions? iOptions,
    AndroidOptions? aOptions,
    LinuxOptions? lOptions,
    WebOptions? webOptions,
    AppleOptions? mOptions,
    WindowsOptions? wOptions,
  }) async => throw Exception('decryption failed');

  @override
  Future<void> deleteAll({
    AppleOptions? iOptions,
    AndroidOptions? aOptions,
    LinuxOptions? lOptions,
    WebOptions? webOptions,
    AppleOptions? mOptions,
    WindowsOptions? wOptions,
  }) async => wiped = true;
}

void main() {
  test(
    'values that cannot be decrypted mean "not paired", and are wiped',
    () async {
      final storage = _UndecryptableStorage();
      final store = SecureCredentialsStore(storage);
      expect(await store.read(), isNull);
      expect(storage.wiped, isTrue);
    },
  );
}
