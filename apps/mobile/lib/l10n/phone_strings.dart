import 'dart:ui';

import 'gen/app_localizations.dart';

/// The texts in the phone's language, else in English, where there is no BuildContext (background worker, system
/// prompts).
AppLocalizations phoneStrings([Locale? locale]) {
  try {
    return lookupAppLocalizations(
      Locale((locale ?? PlatformDispatcher.instance.locale).languageCode),
    );
  } catch (_) {
    return lookupAppLocalizations(const Locale('en'));
  }
}
