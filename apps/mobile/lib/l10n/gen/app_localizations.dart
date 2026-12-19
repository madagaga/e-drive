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

  /// No description provided for @accountBackup.
  ///
  /// In en, this message translates to:
  /// **'Photo backup'**
  String get accountBackup;

  /// No description provided for @backupTitle.
  ///
  /// In en, this message translates to:
  /// **'Photo backup'**
  String get backupTitle;

  /// No description provided for @backupSwitch.
  ///
  /// In en, this message translates to:
  /// **'Back up photos and videos'**
  String get backupSwitch;

  /// No description provided for @backupSwitchSubtitle.
  ///
  /// In en, this message translates to:
  /// **'Copies the new pictures and videos of the selected folders to your instance.'**
  String get backupSwitchSubtitle;

  /// No description provided for @backupPermissionDenied.
  ///
  /// In en, this message translates to:
  /// **'e-drive needs access to your photos and videos. Allow it in the phone settings.'**
  String get backupPermissionDenied;

  /// No description provided for @backupLimitedAccess.
  ///
  /// In en, this message translates to:
  /// **'e-drive only sees the photos you selected. Allow access to all photos to back up everything.'**
  String get backupLimitedAccess;

  /// No description provided for @backupOpenSettings.
  ///
  /// In en, this message translates to:
  /// **'Open settings'**
  String get backupOpenSettings;

  /// No description provided for @backupDestinationSection.
  ///
  /// In en, this message translates to:
  /// **'Destination'**
  String get backupDestinationSection;

  /// No description provided for @backupDefaultSpace.
  ///
  /// In en, this message translates to:
  /// **'Default space'**
  String get backupDefaultSpace;

  /// No description provided for @backupChooseSpace.
  ///
  /// In en, this message translates to:
  /// **'Choose a space'**
  String get backupChooseSpace;

  /// No description provided for @backupSpacesFailed.
  ///
  /// In en, this message translates to:
  /// **'Could not load the spaces of your instance.'**
  String get backupSpacesFailed;

  /// No description provided for @backupDefaultPathHint.
  ///
  /// In en, this message translates to:
  /// **'Folders go to Phone/{device}/<folder name> unless you choose another destination for them.'**
  String backupDefaultPathHint(String device);

  /// No description provided for @backupFoldersSection.
  ///
  /// In en, this message translates to:
  /// **'Folders on this phone'**
  String get backupFoldersSection;

  /// No description provided for @backupNoFolders.
  ///
  /// In en, this message translates to:
  /// **'No pictures or videos found.'**
  String get backupNoFolders;

  /// No description provided for @backupFolderCount.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 item} other{{count} items}}'**
  String backupFolderCount(int count);

  /// No description provided for @backupFolderTo.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 item} other{{count} items}} · to {destination}'**
  String backupFolderTo(int count, String destination);

  /// No description provided for @backupFolderNeedsSpace.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 item} other{{count} items}} · choose a space first'**
  String backupFolderNeedsSpace(int count);

  /// No description provided for @backupEditDestination.
  ///
  /// In en, this message translates to:
  /// **'Destination of this folder'**
  String get backupEditDestination;

  /// No description provided for @backupDestinationDialogTitle.
  ///
  /// In en, this message translates to:
  /// **'Destination of {folder}'**
  String backupDestinationDialogTitle(String folder);

  /// No description provided for @backupDestinationSpace.
  ///
  /// In en, this message translates to:
  /// **'Space'**
  String get backupDestinationSpace;

  /// No description provided for @backupDestinationPath.
  ///
  /// In en, this message translates to:
  /// **'Folder in the space'**
  String get backupDestinationPath;

  /// No description provided for @backupDestinationUseDefault.
  ///
  /// In en, this message translates to:
  /// **'Use the default'**
  String get backupDestinationUseDefault;

  /// No description provided for @backupSave.
  ///
  /// In en, this message translates to:
  /// **'Save'**
  String get backupSave;

  /// No description provided for @backupConditionsSection.
  ///
  /// In en, this message translates to:
  /// **'Conditions'**
  String get backupConditionsSection;

  /// No description provided for @backupWifiOnly.
  ///
  /// In en, this message translates to:
  /// **'Wi-Fi only'**
  String get backupWifiOnly;

  /// No description provided for @backupWifiOnlySubtitle.
  ///
  /// In en, this message translates to:
  /// **'Do not use mobile data.'**
  String get backupWifiOnlySubtitle;

  /// No description provided for @backupChargingOnly.
  ///
  /// In en, this message translates to:
  /// **'Only while charging'**
  String get backupChargingOnly;

  /// No description provided for @backupIncludeVideos.
  ///
  /// In en, this message translates to:
  /// **'Include videos'**
  String get backupIncludeVideos;

  /// No description provided for @backupBatteryWarningTitle.
  ///
  /// In en, this message translates to:
  /// **'Battery optimisation may pause the backup'**
  String get backupBatteryWarningTitle;

  /// No description provided for @backupBatteryWarningBody.
  ///
  /// In en, this message translates to:
  /// **'Android can stop background work to save power. Allow e-drive to run in the background so the backup keeps going.'**
  String get backupBatteryWarningBody;

  /// No description provided for @backupBatteryAllow.
  ///
  /// In en, this message translates to:
  /// **'Allow background activity'**
  String get backupBatteryAllow;

  /// No description provided for @backupChannelName.
  ///
  /// In en, this message translates to:
  /// **'Photo backup'**
  String get backupChannelName;

  /// No description provided for @backupNotificationTitle.
  ///
  /// In en, this message translates to:
  /// **'Backing up photos'**
  String get backupNotificationTitle;

  /// No description provided for @backupNotificationStarting.
  ///
  /// In en, this message translates to:
  /// **'Starting…'**
  String get backupNotificationStarting;

  /// No description provided for @backupNotificationProgress.
  ///
  /// In en, this message translates to:
  /// **'Backing up {done} of {total}'**
  String backupNotificationProgress(int done, int total);

  /// No description provided for @uploadsSettings.
  ///
  /// In en, this message translates to:
  /// **'Backup settings'**
  String get uploadsSettings;

  /// No description provided for @uploadsBackUpNow.
  ///
  /// In en, this message translates to:
  /// **'Back up now'**
  String get uploadsBackUpNow;

  /// No description provided for @uploadsStateOff.
  ///
  /// In en, this message translates to:
  /// **'Backup is off'**
  String get uploadsStateOff;

  /// No description provided for @uploadsStateRunning.
  ///
  /// In en, this message translates to:
  /// **'Backing up…'**
  String get uploadsStateRunning;

  /// No description provided for @uploadsStateWaitingWifi.
  ///
  /// In en, this message translates to:
  /// **'Waiting for Wi-Fi'**
  String get uploadsStateWaitingWifi;

  /// No description provided for @uploadsStateWaitingCharging.
  ///
  /// In en, this message translates to:
  /// **'Waiting for the charger'**
  String get uploadsStateWaitingCharging;

  /// No description provided for @uploadsStateWaitingWifiCharging.
  ///
  /// In en, this message translates to:
  /// **'Waiting for Wi-Fi and the charger'**
  String get uploadsStateWaitingWifiCharging;

  /// No description provided for @uploadsStateWaiting.
  ///
  /// In en, this message translates to:
  /// **'Waiting for the network'**
  String get uploadsStateWaiting;

  /// No description provided for @uploadsStateIdle.
  ///
  /// In en, this message translates to:
  /// **'Everything is backed up'**
  String get uploadsStateIdle;

  /// No description provided for @uploadsStateReady.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 file to back up} other{{count} files to back up}}'**
  String uploadsStateReady(int count);

  /// No description provided for @uploadsStateFirstRun.
  ///
  /// In en, this message translates to:
  /// **'Waiting for the first backup run'**
  String get uploadsStateFirstRun;

  /// No description provided for @uploadsProblemNoAccess.
  ///
  /// In en, this message translates to:
  /// **'e-drive has no access to your photos. Allow it in the phone settings.'**
  String get uploadsProblemNoAccess;

  /// No description provided for @uploadsProblemNoDestination.
  ///
  /// In en, this message translates to:
  /// **'Some selected folders have no destination space.'**
  String get uploadsProblemNoDestination;

  /// No description provided for @uploadsProblemOffline.
  ///
  /// In en, this message translates to:
  /// **'The instance could not be reached. The backup will try again.'**
  String get uploadsProblemOffline;

  /// No description provided for @uploadsLastRun.
  ///
  /// In en, this message translates to:
  /// **'Last run: {time}'**
  String uploadsLastRun(String time);

  /// No description provided for @uploadsNeverRun.
  ///
  /// In en, this message translates to:
  /// **'No run yet'**
  String get uploadsNeverRun;

  /// No description provided for @uploadsSummary.
  ///
  /// In en, this message translates to:
  /// **'{done} backed up · {duplicates} already present · {pending} waiting · {failed} failed'**
  String uploadsSummary(int done, int duplicates, int pending, int failed);

  /// No description provided for @uploadsQueue.
  ///
  /// In en, this message translates to:
  /// **'Queue'**
  String get uploadsQueue;

  /// No description provided for @uploadsQueueEmpty.
  ///
  /// In en, this message translates to:
  /// **'Nothing is waiting.'**
  String get uploadsQueueEmpty;

  /// No description provided for @uploadsRetry.
  ///
  /// In en, this message translates to:
  /// **'Retry'**
  String get uploadsRetry;

  /// No description provided for @uploadsRetryFailed.
  ///
  /// In en, this message translates to:
  /// **'Retry failed files'**
  String get uploadsRetryFailed;

  /// No description provided for @uploadsFileFailed.
  ///
  /// In en, this message translates to:
  /// **'Failed: {error}'**
  String uploadsFileFailed(String error);

  /// No description provided for @uploadsFileWaiting.
  ///
  /// In en, this message translates to:
  /// **'Waiting'**
  String get uploadsFileWaiting;

  /// No description provided for @uploadsFilePreparing.
  ///
  /// In en, this message translates to:
  /// **'Reading the file…'**
  String get uploadsFilePreparing;

  /// No description provided for @uploadsFileQueued.
  ///
  /// In en, this message translates to:
  /// **'Ready to upload'**
  String get uploadsFileQueued;

  /// No description provided for @uploadsFileDone.
  ///
  /// In en, this message translates to:
  /// **'Backed up'**
  String get uploadsFileDone;

  /// No description provided for @uploadsFileDuplicate.
  ///
  /// In en, this message translates to:
  /// **'Already on your instance'**
  String get uploadsFileDuplicate;

  /// No description provided for @uploadsRecent.
  ///
  /// In en, this message translates to:
  /// **'Recent'**
  String get uploadsRecent;

  /// No description provided for @uploadsAlreadyPresent.
  ///
  /// In en, this message translates to:
  /// **'Already on your instance'**
  String get uploadsAlreadyPresent;

  /// No description provided for @uploadsFileHashing.
  ///
  /// In en, this message translates to:
  /// **'Checking with your instance…'**
  String get uploadsFileHashing;

  /// No description provided for @uploadsFilePercent.
  ///
  /// In en, this message translates to:
  /// **'{percent} %'**
  String uploadsFilePercent(int percent);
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
