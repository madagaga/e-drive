import 'package:local_auth/local_auth.dart';
import 'package:local_auth_android/local_auth_android.dart';

import '../../l10n/gen/app_localizations.dart';
import '../../l10n/phone_strings.dart';

/// The system prompt: fingerprint or face, else the screen lock of the phone.
abstract interface class Authenticator {
  Future<bool> authenticate(String reason);
}

/// The texts around the reason: the plugin only has English ones.
AndroidAuthMessages promptMessages(AppLocalizations l10n) =>
    AndroidAuthMessages(
      signInTitle: l10n.lockPromptTitle,
      signInHint: l10n.lockPromptHint,
      cancelButton: l10n.cancel,
    );

class LocalAuthenticator implements Authenticator {
  LocalAuthenticator([LocalAuthentication? auth])
    : _auth = auth ?? LocalAuthentication();

  final LocalAuthentication _auth;

  @override
  Future<bool> authenticate(String reason) async {
    try {
      return await _auth.authenticate(
        localizedReason: reason,
        authMessages: [promptMessages(phoneStrings())],
        persistAcrossBackgrounding: true,
      );
    } catch (_) {
      // Cancelled, locked out after too many attempts, no hardware...: stay locked.
      return false;
    }
  }
}
