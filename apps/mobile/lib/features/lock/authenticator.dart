import 'package:local_auth/local_auth.dart';

/// The system prompt: fingerprint or face, else the screen lock of the phone.
abstract interface class Authenticator {
  Future<bool> authenticate(String reason);
}

class LocalAuthenticator implements Authenticator {
  LocalAuthenticator([LocalAuthentication? auth])
    : _auth = auth ?? LocalAuthentication();

  final LocalAuthentication _auth;

  @override
  Future<bool> authenticate(String reason) async {
    try {
      return await _auth.authenticate(
        localizedReason: reason,
        persistAcrossBackgrounding: true,
      );
    } catch (_) {
      // Cancelled, locked out after too many attempts, no hardware...: stay locked.
      return false;
    }
  }
}
