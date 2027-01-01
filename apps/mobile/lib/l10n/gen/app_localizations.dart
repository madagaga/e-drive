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
  /// **'Phone backup'**
  String get accountBackup;

  /// No description provided for @backupTitle.
  ///
  /// In en, this message translates to:
  /// **'Phone backup'**
  String get backupTitle;

  /// No description provided for @backupSwitch.
  ///
  /// In en, this message translates to:
  /// **'Back up this phone'**
  String get backupSwitch;

  /// No description provided for @backupSwitchSubtitle.
  ///
  /// In en, this message translates to:
  /// **'Copies the new files of the selected folders to your instance.'**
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
  /// **'Default destination'**
  String get backupDefaultSpace;

  /// No description provided for @backupToSortHint.
  ///
  /// In en, this message translates to:
  /// **'Files arrive together in \"To sort\", without subfolders, for you to file later.'**
  String get backupToSortHint;

  /// No description provided for @backupToSortOff.
  ///
  /// In en, this message translates to:
  /// **'Turn it on first in the settings of your instance.'**
  String get backupToSortOff;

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
  /// **'Photos and videos'**
  String get backupFoldersSection;

  /// No description provided for @backupNoFolders.
  ///
  /// In en, this message translates to:
  /// **'No pictures or videos found.'**
  String get backupNoFolders;

  /// No description provided for @backupFoldersNeedAccess.
  ///
  /// In en, this message translates to:
  /// **'Your folders appear here once the backup is on and e-drive may read your photos.'**
  String get backupFoldersNeedAccess;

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

  /// No description provided for @backupFileFoldersSection.
  ///
  /// In en, this message translates to:
  /// **'Other folders'**
  String get backupFileFoldersSection;

  /// No description provided for @backupFileFoldersHint.
  ///
  /// In en, this message translates to:
  /// **'Documents, downloads, music: every file of the folders you add, subfolders included.'**
  String get backupFileFoldersHint;

  /// No description provided for @backupAddFolder.
  ///
  /// In en, this message translates to:
  /// **'Add a folder'**
  String get backupAddFolder;

  /// No description provided for @backupRemoveFolder.
  ///
  /// In en, this message translates to:
  /// **'Remove from the list'**
  String get backupRemoveFolder;

  /// No description provided for @backupFileFolderTo.
  ///
  /// In en, this message translates to:
  /// **'to {destination}'**
  String backupFileFolderTo(String destination);

  /// No description provided for @backupFolderOverlap.
  ///
  /// In en, this message translates to:
  /// **'{folder} was not added: it overlaps {other}, which is already in the list.'**
  String backupFolderOverlap(String folder, String other);

  /// No description provided for @backupPhoneStorage.
  ///
  /// In en, this message translates to:
  /// **'Phone storage'**
  String get backupPhoneStorage;

  /// No description provided for @backupNoSubfolders.
  ///
  /// In en, this message translates to:
  /// **'No folder inside.'**
  String get backupNoSubfolders;

  /// No description provided for @backupFilesAccessTitle.
  ///
  /// In en, this message translates to:
  /// **'Access to your files'**
  String get backupFilesAccessTitle;

  /// No description provided for @backupFilesAccessBody.
  ///
  /// In en, this message translates to:
  /// **'Android only opens folders such as Downloads to apps allowed to access all files. e-drive reads the folders you add and nothing else, and never changes or deletes a file.'**
  String get backupFilesAccessBody;

  /// No description provided for @uploadsProblemNoFilesAccess.
  ///
  /// In en, this message translates to:
  /// **'e-drive may not read your other folders. Allow the access to all files in the phone settings.'**
  String get uploadsProblemNoFilesAccess;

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
  /// **'Phone backup'**
  String get backupChannelName;

  /// No description provided for @backupNotificationTitle.
  ///
  /// In en, this message translates to:
  /// **'Backing up this phone'**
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

  /// No description provided for @uploadsProblemToSortClosed.
  ///
  /// In en, this message translates to:
  /// **'\"To sort\" is off or not available on your instance. The files wait: turn it on, or choose another destination.'**
  String get uploadsProblemToSortClosed;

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

  /// No description provided for @uploadsFileDeleted.
  ///
  /// In en, this message translates to:
  /// **'Deleted on your instance, not sent again'**
  String get uploadsFileDeleted;

  /// No description provided for @uploadsDeletedSection.
  ///
  /// In en, this message translates to:
  /// **'Deleted on your instance'**
  String get uploadsDeletedSection;

  /// No description provided for @uploadsDeletedCount.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 deleted on the instance} other{{count} deleted on the instance}}'**
  String uploadsDeletedCount(int count);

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

  /// No description provided for @searchHint.
  ///
  /// In en, this message translates to:
  /// **'Search e-drive'**
  String get searchHint;

  /// No description provided for @search.
  ///
  /// In en, this message translates to:
  /// **'Search'**
  String get search;

  /// No description provided for @searchPrompt.
  ///
  /// In en, this message translates to:
  /// **'Type the name of a file, or words it contains.'**
  String get searchPrompt;

  /// No description provided for @searchEmpty.
  ///
  /// In en, this message translates to:
  /// **'Nothing found.'**
  String get searchEmpty;

  /// No description provided for @homeRecent.
  ///
  /// In en, this message translates to:
  /// **'Recent'**
  String get homeRecent;

  /// No description provided for @seeAll.
  ///
  /// In en, this message translates to:
  /// **'See all'**
  String get seeAll;

  /// No description provided for @homeRecentEmpty.
  ///
  /// In en, this message translates to:
  /// **'No recent files.'**
  String get homeRecentEmpty;

  /// No description provided for @homeCategories.
  ///
  /// In en, this message translates to:
  /// **'Categories'**
  String get homeCategories;

  /// No description provided for @homeCollections.
  ///
  /// In en, this message translates to:
  /// **'Collections'**
  String get homeCollections;

  /// No description provided for @homeSpaces.
  ///
  /// In en, this message translates to:
  /// **'Spaces'**
  String get homeSpaces;

  /// No description provided for @homeNoSpaces.
  ///
  /// In en, this message translates to:
  /// **'No space on this instance yet.'**
  String get homeNoSpaces;

  /// No description provided for @homeItems.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 item} other{{count} items}}'**
  String homeItems(int count);

  /// No description provided for @spaceUsage.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 file} other{{count} files}} · {size}'**
  String spaceUsage(int count, String size);

  /// No description provided for @spaceOffline.
  ///
  /// In en, this message translates to:
  /// **'Offline'**
  String get spaceOffline;

  /// No description provided for @spaceSuspended.
  ///
  /// In en, this message translates to:
  /// **'Suspended'**
  String get spaceSuspended;

  /// No description provided for @catImages.
  ///
  /// In en, this message translates to:
  /// **'Images'**
  String get catImages;

  /// No description provided for @catVideos.
  ///
  /// In en, this message translates to:
  /// **'Videos'**
  String get catVideos;

  /// No description provided for @catDocuments.
  ///
  /// In en, this message translates to:
  /// **'Documents'**
  String get catDocuments;

  /// No description provided for @catAudio.
  ///
  /// In en, this message translates to:
  /// **'Audio'**
  String get catAudio;

  /// No description provided for @catArchives.
  ///
  /// In en, this message translates to:
  /// **'Archives'**
  String get catArchives;

  /// No description provided for @catOther.
  ///
  /// In en, this message translates to:
  /// **'Other'**
  String get catOther;

  /// No description provided for @collFavorites.
  ///
  /// In en, this message translates to:
  /// **'Favourites'**
  String get collFavorites;

  /// No description provided for @collInbox.
  ///
  /// In en, this message translates to:
  /// **'To sort'**
  String get collInbox;

  /// No description provided for @collAlbums.
  ///
  /// In en, this message translates to:
  /// **'Albums'**
  String get collAlbums;

  /// No description provided for @collLinks.
  ///
  /// In en, this message translates to:
  /// **'Shared links'**
  String get collLinks;

  /// No description provided for @tabAll.
  ///
  /// In en, this message translates to:
  /// **'All'**
  String get tabAll;

  /// No description provided for @viewList.
  ///
  /// In en, this message translates to:
  /// **'Show as a list'**
  String get viewList;

  /// No description provided for @viewGrid.
  ///
  /// In en, this message translates to:
  /// **'Show as a grid'**
  String get viewGrid;

  /// No description provided for @today.
  ///
  /// In en, this message translates to:
  /// **'Today'**
  String get today;

  /// No description provided for @yesterday.
  ///
  /// In en, this message translates to:
  /// **'Yesterday'**
  String get yesterday;

  /// No description provided for @emptyHere.
  ///
  /// In en, this message translates to:
  /// **'Nothing here.'**
  String get emptyHere;

  /// No description provided for @emptyPhotos.
  ///
  /// In en, this message translates to:
  /// **'No photos or videos yet.'**
  String get emptyPhotos;

  /// No description provided for @jumpToDate.
  ///
  /// In en, this message translates to:
  /// **'Go to a month'**
  String get jumpToDate;

  /// No description provided for @jumpedTo.
  ///
  /// In en, this message translates to:
  /// **'From {date}'**
  String jumpedTo(String date);

  /// No description provided for @backToLatest.
  ///
  /// In en, this message translates to:
  /// **'Back to the latest'**
  String get backToLatest;

  /// No description provided for @errorOffline.
  ///
  /// In en, this message translates to:
  /// **'Could not reach your instance. Check the connection.'**
  String get errorOffline;

  /// No description provided for @errorServer.
  ///
  /// In en, this message translates to:
  /// **'Your instance answered with an error.'**
  String get errorServer;

  /// No description provided for @errorNotFound.
  ///
  /// In en, this message translates to:
  /// **'This no longer exists on your instance.'**
  String get errorNotFound;

  /// No description provided for @retry.
  ///
  /// In en, this message translates to:
  /// **'Retry'**
  String get retry;

  /// No description provided for @skippedOffline.
  ///
  /// In en, this message translates to:
  /// **'Offline or suspended spaces are not included.'**
  String get skippedOffline;

  /// No description provided for @albumCount.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 item} other{{count} items}}'**
  String albumCount(int count);

  /// No description provided for @noAlbums.
  ///
  /// In en, this message translates to:
  /// **'No album yet.'**
  String get noAlbums;

  /// No description provided for @noLinks.
  ///
  /// In en, this message translates to:
  /// **'No shared link.'**
  String get noLinks;

  /// No description provided for @linkExpires.
  ///
  /// In en, this message translates to:
  /// **'Expires {date}'**
  String linkExpires(String date);

  /// No description provided for @linkActive.
  ///
  /// In en, this message translates to:
  /// **'Active'**
  String get linkActive;

  /// No description provided for @linkExpired.
  ///
  /// In en, this message translates to:
  /// **'Expired'**
  String get linkExpired;

  /// No description provided for @linkRevoked.
  ///
  /// In en, this message translates to:
  /// **'Revoked'**
  String get linkRevoked;

  /// No description provided for @linkExhausted.
  ///
  /// In en, this message translates to:
  /// **'Download limit reached'**
  String get linkExhausted;

  /// No description provided for @linkBroken.
  ///
  /// In en, this message translates to:
  /// **'The file is gone'**
  String get linkBroken;

  /// No description provided for @linkConsumed.
  ///
  /// In en, this message translates to:
  /// **'Already used'**
  String get linkConsumed;

  /// No description provided for @download.
  ///
  /// In en, this message translates to:
  /// **'Download'**
  String get download;

  /// No description provided for @info.
  ///
  /// In en, this message translates to:
  /// **'Information'**
  String get info;

  /// No description provided for @infoName.
  ///
  /// In en, this message translates to:
  /// **'Name'**
  String get infoName;

  /// No description provided for @infoSize.
  ///
  /// In en, this message translates to:
  /// **'Size'**
  String get infoSize;

  /// No description provided for @infoDate.
  ///
  /// In en, this message translates to:
  /// **'Date'**
  String get infoDate;

  /// No description provided for @infoFolder.
  ///
  /// In en, this message translates to:
  /// **'Folder'**
  String get infoFolder;

  /// No description provided for @infoSpace.
  ///
  /// In en, this message translates to:
  /// **'Space'**
  String get infoSpace;

  /// No description provided for @infoCamera.
  ///
  /// In en, this message translates to:
  /// **'Camera'**
  String get infoCamera;

  /// No description provided for @infoDimensions.
  ///
  /// In en, this message translates to:
  /// **'Dimensions'**
  String get infoDimensions;

  /// No description provided for @viewerPosition.
  ///
  /// In en, this message translates to:
  /// **'{index} of {total}'**
  String viewerPosition(int index, int total);

  /// No description provided for @viewerNoPreview.
  ///
  /// In en, this message translates to:
  /// **'No preview is available for this file.'**
  String get viewerNoPreview;

  /// No description provided for @viewerVideoFailed.
  ///
  /// In en, this message translates to:
  /// **'This video cannot be played here. You can download it.'**
  String get viewerVideoFailed;

  /// No description provided for @play.
  ///
  /// In en, this message translates to:
  /// **'Play'**
  String get play;

  /// No description provided for @pause.
  ///
  /// In en, this message translates to:
  /// **'Pause'**
  String get pause;

  /// No description provided for @downloadWaiting.
  ///
  /// In en, this message translates to:
  /// **'Waiting'**
  String get downloadWaiting;

  /// No description provided for @downloadProgress.
  ///
  /// In en, this message translates to:
  /// **'{done} of {total}'**
  String downloadProgress(String done, String total);

  /// No description provided for @downloadDone.
  ///
  /// In en, this message translates to:
  /// **'Downloaded'**
  String get downloadDone;

  /// No description provided for @downloadFailed.
  ///
  /// In en, this message translates to:
  /// **'Download failed'**
  String get downloadFailed;

  /// No description provided for @downloadMore.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 more} other{{count} more}}'**
  String downloadMore(int count);

  /// No description provided for @downloadOpen.
  ///
  /// In en, this message translates to:
  /// **'Open'**
  String get downloadOpen;

  /// No description provided for @downloadShare.
  ///
  /// In en, this message translates to:
  /// **'Share'**
  String get downloadShare;

  /// No description provided for @downloadNoApp.
  ///
  /// In en, this message translates to:
  /// **'No app on this phone can open this file.'**
  String get downloadNoApp;

  /// No description provided for @cancel.
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get cancel;

  /// No description provided for @dismiss.
  ///
  /// In en, this message translates to:
  /// **'Dismiss'**
  String get dismiss;

  /// No description provided for @favorite.
  ///
  /// In en, this message translates to:
  /// **'Favourite'**
  String get favorite;

  /// No description provided for @sizeB.
  ///
  /// In en, this message translates to:
  /// **'{n} B'**
  String sizeB(String n);

  /// No description provided for @sizeKB.
  ///
  /// In en, this message translates to:
  /// **'{n} KB'**
  String sizeKB(String n);

  /// No description provided for @sizeMB.
  ///
  /// In en, this message translates to:
  /// **'{n} MB'**
  String sizeMB(String n);

  /// No description provided for @sizeGB.
  ///
  /// In en, this message translates to:
  /// **'{n} GB'**
  String sizeGB(String n);

  /// No description provided for @sizeTB.
  ///
  /// In en, this message translates to:
  /// **'{n} TB'**
  String sizeTB(String n);

  /// No description provided for @shareTitle.
  ///
  /// In en, this message translates to:
  /// **'Send to e-drive'**
  String get shareTitle;

  /// No description provided for @shareDestination.
  ///
  /// In en, this message translates to:
  /// **'Destination'**
  String get shareDestination;

  /// No description provided for @shareDefaultDestination.
  ///
  /// In en, this message translates to:
  /// **'Destination of shared files'**
  String get shareDefaultDestination;

  /// No description provided for @shareAutomatic.
  ///
  /// In en, this message translates to:
  /// **'Automatic'**
  String get shareAutomatic;

  /// No description provided for @shareAutomaticHint.
  ///
  /// In en, this message translates to:
  /// **'\"To sort\" when your instance has it, else the default space of the backup.'**
  String get shareAutomaticHint;

  /// No description provided for @shareLooking.
  ///
  /// In en, this message translates to:
  /// **'Looking for the destination…'**
  String get shareLooking;

  /// No description provided for @shareChooseDestination.
  ///
  /// In en, this message translates to:
  /// **'Choose where to send'**
  String get shareChooseDestination;

  /// No description provided for @shareChooseFolder.
  ///
  /// In en, this message translates to:
  /// **'Choose this folder'**
  String get shareChooseFolder;

  /// No description provided for @shareSend.
  ///
  /// In en, this message translates to:
  /// **'Send'**
  String get shareSend;

  /// No description provided for @shareNothing.
  ///
  /// In en, this message translates to:
  /// **'There is no file to send.'**
  String get shareNothing;

  /// No description provided for @shareRefused.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 item cannot be sent.} other{{count} items cannot be sent.}}'**
  String shareRefused(int count);

  /// No description provided for @shareCopying.
  ///
  /// In en, this message translates to:
  /// **'Preparing file {index} of {total}…'**
  String shareCopying(int index, int total);

  /// No description provided for @shareNoSpace.
  ///
  /// In en, this message translates to:
  /// **'Not enough free space on the phone to prepare these files.'**
  String get shareNoSpace;

  /// No description provided for @shareUnreadable.
  ///
  /// In en, this message translates to:
  /// **'A file could not be read. Share it again from the other app.'**
  String get shareUnreadable;

  /// No description provided for @shareUnexpected.
  ///
  /// In en, this message translates to:
  /// **'The files could not be prepared. Try again.'**
  String get shareUnexpected;

  /// No description provided for @shareNotPaired.
  ///
  /// In en, this message translates to:
  /// **'This phone is not paired with an instance. Pair it first, then share the files again.'**
  String get shareNotPaired;

  /// No description provided for @shareChannelName.
  ///
  /// In en, this message translates to:
  /// **'Shared files'**
  String get shareChannelName;

  /// No description provided for @shareNotificationTitle.
  ///
  /// In en, this message translates to:
  /// **'Sending to e-drive'**
  String get shareNotificationTitle;

  /// No description provided for @shareNotificationProgress.
  ///
  /// In en, this message translates to:
  /// **'Sending file {done} of {total}'**
  String shareNotificationProgress(int done, int total);

  /// No description provided for @uploadsShared.
  ///
  /// In en, this message translates to:
  /// **'Shared with e-drive'**
  String get uploadsShared;

  /// No description provided for @uploadsShareDone.
  ///
  /// In en, this message translates to:
  /// **'Sent'**
  String get uploadsShareDone;

  /// No description provided for @uploadsShareFailedDestination.
  ///
  /// In en, this message translates to:
  /// **'Failed: the destination does not accept files'**
  String get uploadsShareFailedDestination;

  /// No description provided for @uploadsShareFailedTooLarge.
  ///
  /// In en, this message translates to:
  /// **'Failed: the file is too large for the instance'**
  String get uploadsShareFailedTooLarge;

  /// No description provided for @uploadsShareFailedRejected.
  ///
  /// In en, this message translates to:
  /// **'Failed: refused by the instance'**
  String get uploadsShareFailedRejected;

  /// No description provided for @uploadsShareFailedMissing.
  ///
  /// In en, this message translates to:
  /// **'Failed: the file cannot be read any more'**
  String get uploadsShareFailedMissing;

  /// No description provided for @uploadsShareRemove.
  ///
  /// In en, this message translates to:
  /// **'Remove'**
  String get uploadsShareRemove;

  /// No description provided for @uploadsStateRetrying.
  ///
  /// In en, this message translates to:
  /// **'Will try again shortly'**
  String get uploadsStateRetrying;

  /// No description provided for @spaceFree.
  ///
  /// In en, this message translates to:
  /// **'{free} free of {total}'**
  String spaceFree(String free, String total);

  /// No description provided for @accountConnected.
  ///
  /// In en, this message translates to:
  /// **'Connected'**
  String get accountConnected;

  /// No description provided for @accountUnreachable.
  ///
  /// In en, this message translates to:
  /// **'Unreachable'**
  String get accountUnreachable;

  /// No description provided for @accountChecking.
  ///
  /// In en, this message translates to:
  /// **'Checking…'**
  String get accountChecking;

  /// No description provided for @accountApp.
  ///
  /// In en, this message translates to:
  /// **'App'**
  String get accountApp;

  /// No description provided for @accountSecurity.
  ///
  /// In en, this message translates to:
  /// **'Security'**
  String get accountSecurity;

  /// No description provided for @accountAbout.
  ///
  /// In en, this message translates to:
  /// **'Version and updates'**
  String get accountAbout;

  /// No description provided for @accountAppearance.
  ///
  /// In en, this message translates to:
  /// **'Appearance'**
  String get accountAppearance;

  /// No description provided for @themeSystem.
  ///
  /// In en, this message translates to:
  /// **'Same as the phone'**
  String get themeSystem;

  /// No description provided for @themeLight.
  ///
  /// In en, this message translates to:
  /// **'Light'**
  String get themeLight;

  /// No description provided for @themeDark.
  ///
  /// In en, this message translates to:
  /// **'Dark'**
  String get themeDark;

  /// No description provided for @accountCache.
  ///
  /// In en, this message translates to:
  /// **'Thumbnail cache'**
  String get accountCache;

  /// No description provided for @accountClear.
  ///
  /// In en, this message translates to:
  /// **'Clear'**
  String get accountClear;

  /// No description provided for @accountNotifications.
  ///
  /// In en, this message translates to:
  /// **'Notifications'**
  String get accountNotifications;

  /// No description provided for @accountNotificationsHint.
  ///
  /// In en, this message translates to:
  /// **'Opens the notification settings of the phone'**
  String get accountNotificationsHint;

  /// No description provided for @accountLock.
  ///
  /// In en, this message translates to:
  /// **'App lock'**
  String get accountLock;

  /// No description provided for @accountLockHint.
  ///
  /// In en, this message translates to:
  /// **'Fingerprint, face or screen lock to open the app, with no preview or screenshot of it. It protects access to the app only: it encrypts nothing, on the phone or on the instance.'**
  String get accountLockHint;

  /// No description provided for @accountVersion.
  ///
  /// In en, this message translates to:
  /// **'e-drive {version}'**
  String accountVersion(String version);

  /// No description provided for @accountLicences.
  ///
  /// In en, this message translates to:
  /// **'Open-source licences'**
  String get accountLicences;

  /// No description provided for @lockTitle.
  ///
  /// In en, this message translates to:
  /// **'e-drive is locked'**
  String get lockTitle;

  /// No description provided for @lockUnlock.
  ///
  /// In en, this message translates to:
  /// **'Unlock'**
  String get lockUnlock;

  /// No description provided for @lockPromptTitle.
  ///
  /// In en, this message translates to:
  /// **'Confirm it is you'**
  String get lockPromptTitle;

  /// No description provided for @lockPromptHint.
  ///
  /// In en, this message translates to:
  /// **'Fingerprint, face or screen lock'**
  String get lockPromptHint;

  /// No description provided for @lockReason.
  ///
  /// In en, this message translates to:
  /// **'Unlock e-drive'**
  String get lockReason;

  /// No description provided for @lockEnableReason.
  ///
  /// In en, this message translates to:
  /// **'Turn on the app lock'**
  String get lockEnableReason;

  /// No description provided for @lockDisableReason.
  ///
  /// In en, this message translates to:
  /// **'Turn off the app lock'**
  String get lockDisableReason;

  /// No description provided for @lockNeedsScreenLock.
  ///
  /// In en, this message translates to:
  /// **'Set a screen lock on the phone first.'**
  String get lockNeedsScreenLock;

  /// No description provided for @lockGoneTitle.
  ///
  /// In en, this message translates to:
  /// **'This phone has no screen lock any more'**
  String get lockGoneTitle;

  /// No description provided for @lockGoneBody.
  ///
  /// In en, this message translates to:
  /// **'The app lock relies on it, so it will be turned off. Set a screen lock again, then turn the app lock back on in Account.'**
  String get lockGoneBody;

  /// No description provided for @lockContinue.
  ///
  /// In en, this message translates to:
  /// **'Turn off and continue'**
  String get lockContinue;

  /// No description provided for @updateTitle.
  ///
  /// In en, this message translates to:
  /// **'Update'**
  String get updateTitle;

  /// No description provided for @updateTo.
  ///
  /// In en, this message translates to:
  /// **'Update to {version}'**
  String updateTo(String version);

  /// No description provided for @updateExplain.
  ///
  /// In en, this message translates to:
  /// **'Version {version} ({size}) is downloaded from your instance, then Android asks you to install it.'**
  String updateExplain(String version, String size);

  /// No description provided for @updateStart.
  ///
  /// In en, this message translates to:
  /// **'Download and install'**
  String get updateStart;

  /// No description provided for @updateAllow.
  ///
  /// In en, this message translates to:
  /// **'Allow e-drive to install apps in the phone settings, then come back.'**
  String get updateAllow;

  /// No description provided for @updateNone.
  ///
  /// In en, this message translates to:
  /// **'Your instance has no newer app to offer. Ask whoever runs it.'**
  String get updateNone;

  /// No description provided for @updateNoSpace.
  ///
  /// In en, this message translates to:
  /// **'Not enough free space on the phone.'**
  String get updateNoSpace;

  /// No description provided for @updateNetwork.
  ///
  /// In en, this message translates to:
  /// **'The download failed. Check the connection.'**
  String get updateNetwork;

  /// No description provided for @updateCorrupted.
  ///
  /// In en, this message translates to:
  /// **'The downloaded file is not the one your instance announced. It was deleted.'**
  String get updateCorrupted;

  /// No description provided for @updateWrongPackage.
  ///
  /// In en, this message translates to:
  /// **'The downloaded file is not e-drive. It was deleted.'**
  String get updateWrongPackage;

  /// No description provided for @updateWrongSignature.
  ///
  /// In en, this message translates to:
  /// **'This update is signed with another key than the installed app, so Android cannot install it over it. Uninstall e-drive, install the new version, then pair the phone again.'**
  String get updateWrongSignature;

  /// No description provided for @updateNotNewer.
  ///
  /// In en, this message translates to:
  /// **'The downloaded app is not newer than the installed one.'**
  String get updateNotNewer;

  /// No description provided for @updateUnreadable.
  ///
  /// In en, this message translates to:
  /// **'The update could not be opened.'**
  String get updateUnreadable;

  /// No description provided for @tooOldTitle.
  ///
  /// In en, this message translates to:
  /// **'Update needed'**
  String get tooOldTitle;

  /// No description provided for @tooOldBody.
  ///
  /// In en, this message translates to:
  /// **'This app ({installed}) is too old for your instance, which needs {minimum} or later. The photo backup keeps its queue.'**
  String tooOldBody(String installed, String minimum);

  /// No description provided for @tooOldCheckAgain.
  ///
  /// In en, this message translates to:
  /// **'Check again'**
  String get tooOldCheckAgain;

  /// No description provided for @uploadsStateIdleDeleted.
  ///
  /// In en, this message translates to:
  /// **'Backed up, except what you deleted on the instance'**
  String get uploadsStateIdleDeleted;

  /// No description provided for @sortOneByOne.
  ///
  /// In en, this message translates to:
  /// **'Sort one by one'**
  String get sortOneByOne;

  /// No description provided for @sortPosition.
  ///
  /// In en, this message translates to:
  /// **'{index} of {total}'**
  String sortPosition(int index, int total);

  /// No description provided for @sortLeave.
  ///
  /// In en, this message translates to:
  /// **'Leave'**
  String get sortLeave;

  /// No description provided for @sortRecent.
  ///
  /// In en, this message translates to:
  /// **'Send to:'**
  String get sortRecent;

  /// No description provided for @sortKeep.
  ///
  /// In en, this message translates to:
  /// **'Leave it here'**
  String get sortKeep;

  /// No description provided for @sortDelete.
  ///
  /// In en, this message translates to:
  /// **'Delete'**
  String get sortDelete;

  /// No description provided for @sortAccept.
  ///
  /// In en, this message translates to:
  /// **'Accept'**
  String get sortAccept;

  /// No description provided for @sortElsewhere.
  ///
  /// In en, this message translates to:
  /// **'Elsewhere…'**
  String get sortElsewhere;

  /// No description provided for @sortChooseFolder.
  ///
  /// In en, this message translates to:
  /// **'Choose a folder'**
  String get sortChooseFolder;

  /// No description provided for @sortPrevious.
  ///
  /// In en, this message translates to:
  /// **'Previous'**
  String get sortPrevious;

  /// No description provided for @sortSkip.
  ///
  /// In en, this message translates to:
  /// **'Skip'**
  String get sortSkip;

  /// No description provided for @sortNext.
  ///
  /// In en, this message translates to:
  /// **'Next'**
  String get sortNext;

  /// No description provided for @sortUndo.
  ///
  /// In en, this message translates to:
  /// **'Undo'**
  String get sortUndo;

  /// No description provided for @sortUndoLast.
  ///
  /// In en, this message translates to:
  /// **'Undo the last one'**
  String get sortUndoLast;

  /// No description provided for @sortSortedTo.
  ///
  /// In en, this message translates to:
  /// **'Sorted: {path}'**
  String sortSortedTo(String path);

  /// No description provided for @sortMovingTo.
  ///
  /// In en, this message translates to:
  /// **'Moving to {space}…'**
  String sortMovingTo(String space);

  /// No description provided for @sortStays.
  ///
  /// In en, this message translates to:
  /// **'Stays where it is'**
  String get sortStays;

  /// No description provided for @sortInTrash.
  ///
  /// In en, this message translates to:
  /// **'In the trash'**
  String get sortInTrash;

  /// No description provided for @sortFailed.
  ///
  /// In en, this message translates to:
  /// **'“{name}”: {error}'**
  String sortFailed(String name, String error);

  /// No description provided for @sortNothing.
  ///
  /// In en, this message translates to:
  /// **'Nothing to sort'**
  String get sortNothing;

  /// No description provided for @sortNoSuggestion.
  ///
  /// In en, this message translates to:
  /// **'No suggestion'**
  String get sortNoSuggestion;

  /// No description provided for @sortNewFolder.
  ///
  /// In en, this message translates to:
  /// **'new folder'**
  String get sortNewFolder;

  /// No description provided for @sortDestinationIn.
  ///
  /// In en, this message translates to:
  /// **'{path} · {space}'**
  String sortDestinationIn(String path, String space);

  /// No description provided for @sortUnit.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{Folder · {count} item} other{Folder · {count} items}}'**
  String sortUnit(int count);

  /// No description provided for @sortReadOnly.
  ///
  /// In en, this message translates to:
  /// **'This space is read-only: its files cannot be moved.'**
  String get sortReadOnly;

  /// No description provided for @sortUpdateInstance.
  ///
  /// In en, this message translates to:
  /// **'Update your instance to sort from the phone.'**
  String get sortUpdateInstance;

  /// No description provided for @sortDoneTitle.
  ///
  /// In en, this message translates to:
  /// **'You went through everything'**
  String get sortDoneTitle;

  /// No description provided for @sortCountSorted.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} sorted} other{{count} sorted}}'**
  String sortCountSorted(int count);

  /// No description provided for @sortCountDeleted.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} deleted} other{{count} deleted}}'**
  String sortCountDeleted(int count);

  /// No description provided for @sortCountLeft.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} left where it is} other{{count} left where they are}}'**
  String sortCountLeft(int count);

  /// No description provided for @sortCountSkipped.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} skipped} other{{count} skipped}}'**
  String sortCountSkipped(int count);

  /// No description provided for @sortAgain.
  ///
  /// In en, this message translates to:
  /// **'Go through the skipped ones'**
  String get sortAgain;

  /// No description provided for @sortFinish.
  ///
  /// In en, this message translates to:
  /// **'Back to the list'**
  String get sortFinish;

  /// No description provided for @sortReasonJournal.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} similar file was moved to {path}} other{{count} similar files were moved to {path}}}'**
  String sortReasonJournal(int count, String path);

  /// No description provided for @sortReasonRule.
  ///
  /// In en, this message translates to:
  /// **'Rule “{rule}”'**
  String sortReasonRule(String rule);

  /// No description provided for @sortReasonFolderName.
  ///
  /// In en, this message translates to:
  /// **'File name matches folder “{folder}”'**
  String sortReasonFolderName(String folder);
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
