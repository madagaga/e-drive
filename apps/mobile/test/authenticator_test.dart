import 'dart:ui';

import 'package:edrive/features/lock/authenticator.dart';
import 'package:edrive/l10n/phone_strings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:local_auth_android/local_auth_android.dart';

void main() {
  test('the system prompt speaks the language of the phone', () {
    final args = promptMessages(phoneStrings(const Locale('fr', 'CA'))).args;
    expect(args['signInTitle'], 'Confirmez votre identité');
    expect(args['biometricHint'], isNot(androidSignInHint));
    expect(args['cancelButton'], 'Annuler');
  });

  test('an unsupported language falls back to English', () {
    expect(phoneStrings(const Locale('ja')).cancel, 'Cancel');
  });
}
