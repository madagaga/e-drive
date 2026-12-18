import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';
import 'app_localizations_fr.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'gen/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations)!;
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('en'),
    Locale('fr'),
  ];

  /// No description provided for @appTitle.
  ///
  /// In en, this message translates to:
  /// **'e-drive'**
  String get appTitle;

  /// No description provided for @pairTitle.
  ///
  /// In en, this message translates to:
  /// **'Pair this phone'**
  String get pairTitle;

  /// No description provided for @pairInstruction.
  ///
  /// In en, this message translates to:
  /// **'On your computer open e-drive › Settings › Sessions & devices › Add a phone, then aim at the QR code'**
  String get pairInstruction;

  /// No description provided for @pairTorch.
  ///
  /// In en, this message translates to:
  /// **'Torch'**
  String get pairTorch;

  /// No description provided for @pairEnterByHand.
  ///
  /// In en, this message translates to:
  /// **'Enter the address by hand'**
  String get pairEnterByHand;

  /// No description provided for @pairCameraUnavailable.
  ///
  /// In en, this message translates to:
  /// **'The camera is not available. Allow camera access in the phone settings, or enter the address by hand.'**
  String get pairCameraUnavailable;

  /// No description provided for @pairInvalidQr.
  ///
  /// In en, this message translates to:
  /// **'This is not an e-drive pairing code.'**
  String get pairInvalidQr;

  /// No description provided for @pairConnecting.
  ///
  /// In en, this message translates to:
  /// **'Contacting {host}…'**
  String pairConnecting(String host);

  /// No description provided for @pairRecognised.
  ///
  /// In en, this message translates to:
  /// **'Code recognised · {host} · e-drive {version}'**
  String pairRecognised(String host, String version);

  /// No description provided for @pairWaiting.
  ///
  /// In en, this message translates to:
  /// **'Waiting for confirmation on your computer…'**
  String get pairWaiting;

  /// No description provided for @pairCancel.
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get pairCancel;

  /// No description provided for @pairScanAgain.
  ///
  /// In en, this message translates to:
  /// **'Scan again'**
  String get pairScanAgain;

  /// No description provided for @pairDenied.
  ///
  /// In en, this message translates to:
  /// **'The request was refused on your computer.'**
  String get pairDenied;

  /// No description provided for @pairExpired.
  ///
  /// In en, this message translates to:
  /// **'This code has expired. Show a new one on your computer.'**
  String get pairExpired;

  /// No description provided for @pairProblemInvalidCode.
  ///
  /// In en, this message translates to:
  /// **'This code is not valid any more. Show a new one on your computer.'**
  String get pairProblemInvalidCode;

  /// No description provided for @pairProblemRateLimited.
  ///
  /// In en, this message translates to:
  /// **'Too many attempts. Wait a few minutes and try again.'**
  String get pairProblemRateLimited;

  /// No description provided for @pairProblemNetwork.
  ///
  /// In en, this message translates to:
  /// **'Could not reach the instance. Check the address, and that the phone can reach it (same network for a LAN address).'**
  String get pairProblemNetwork;

  /// No description provided for @pairProblemCollected.
  ///
  /// In en, this message translates to:
  /// **'This pairing was already completed. Show a new code on your computer.'**
  String get pairProblemCollected;

  /// No description provided for @pairProblemUnexpected.
  ///
  /// In en, this message translates to:
  /// **'The instance answered something unexpected. Is the address an e-drive instance?'**
  String get pairProblemUnexpected;

  /// No description provided for @pairRevoked.
  ///
  /// In en, this message translates to:
  /// **'This phone is no longer paired with the instance. Pair it again to continue.'**
  String get pairRevoked;

  /// No description provided for @manualTitle.
  ///
  /// In en, this message translates to:
  /// **'Enter the address by hand'**
  String get manualTitle;

  /// No description provided for @manualAddressLabel.
  ///
  /// In en, this message translates to:
  /// **'Instance address'**
  String get manualAddressLabel;

  /// No description provided for @manualAddressHint.
  ///
  /// In en, this message translates to:
  /// **'https://drive.example.org'**
  String get manualAddressHint;

  /// No description provided for @manualCodeLabel.
  ///
  /// In en, this message translates to:
  /// **'Pairing code'**
  String get manualCodeLabel;

  /// No description provided for @manualCodeHelp.
  ///
  /// In en, this message translates to:
  /// **'Shown under the QR code in the Add a phone dialog of the web interface.'**
  String get manualCodeHelp;

  /// No description provided for @manualSubmit.
  ///
  /// In en, this message translates to:
  /// **'Pair'**
  String get manualSubmit;

  /// No description provided for @manualInvalid.
  ///
  /// In en, this message translates to:
  /// **'Check the address and the code.'**
  String get manualInvalid;

  /// No description provided for @navHome.
  ///
  /// In en, this message translates to:
  /// **'Home'**
  String get navHome;

  /// No description provided for @navPhotos.
  ///
  /// In en, this message translates to:
  /// **'Photos'**
  String get navPhotos;

  /// No description provided for @navUploads.
  ///
  /// In en, this message translates to:
  /// **'Uploads'**
  String get navUploads;

  /// No description provided for @navAccount.
  ///
  /// In en, this message translates to:
  /// **'Account'**
  String get navAccount;

  /// No description provided for @homeConnected.
  ///
  /// In en, this message translates to:
  /// **'Connected to {host}'**
  String homeConnected(String host);

  /// No description provided for @comingSoon.
  ///
  /// In en, this message translates to:
  /// **'Coming soon.'**
  String get comingSoon;

  /// No description provided for @accountInstance.
  ///
  /// In en, this message translates to:
  /// **'Instance'**
  String get accountInstance;

  /// No description provided for @accountUnpair.
  ///
  /// In en, this message translates to:
  /// **'Unpair this phone'**
  String get accountUnpair;

  /// No description provided for @unpairConfirmTitle.
  ///
  /// In en, this message translates to:
  /// **'Unpair this phone?'**
  String get unpairConfirmTitle;

  /// No description provided for @unpairConfirmBody.
  ///
  /// In en, this message translates to:
  /// **'The phone is removed from your instance and forgets its credentials. You can pair it again with a new code.'**
  String get unpairConfirmBody;

  /// No description provided for @unpairConfirm.
  ///
  /// In en, this message translates to:
  /// **'Unpair'**
  String get unpairConfirm;

  /// No description provided for @unpairFailedTitle.
  ///
  /// In en, this message translates to:
  /// **'Instance unreachable'**
  String get unpairFailedTitle;

  /// No description provided for @unpairFailedBody.
  ///
  /// In en, this message translates to:
  /// **'The phone could not be removed from the instance. If you unpair anyway, it stays listed under Settings › Sessions & devices until you remove it there.'**
  String get unpairFailedBody;

  /// No description provided for @unpairAnyway.
  ///
  /// In en, this message translates to:
  /// **'Unpair anyway'**
  String get unpairAnyway;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en', 'fr'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return AppLocalizationsEn();
    case 'fr':
      return AppLocalizationsFr();
  }

  throw FlutterError(
    'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
