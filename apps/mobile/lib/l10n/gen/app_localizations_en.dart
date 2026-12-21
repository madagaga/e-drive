// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get appTitle => 'e-drive';

  @override
  String get pairTitle => 'Pair this phone';

  @override
  String get pairInstruction =>
      'On your computer open e-drive › Settings › Sessions & devices › Add a phone, then aim at the QR code';

  @override
  String get pairTorch => 'Torch';

  @override
  String get pairEnterByHand => 'Enter the address by hand';

  @override
  String get pairCameraUnavailable =>
      'The camera is not available. Allow camera access in the phone settings, or enter the address by hand.';

  @override
  String get pairInvalidQr => 'This is not an e-drive pairing code.';

  @override
  String pairConnecting(String host) {
    return 'Contacting $host…';
  }

  @override
  String pairRecognised(String host, String version) {
    return 'Code recognised · $host · e-drive $version';
  }

  @override
  String get pairWaiting => 'Waiting for confirmation on your computer…';

  @override
  String get pairCancel => 'Cancel';

  @override
  String get pairScanAgain => 'Scan again';

  @override
  String get pairDenied => 'The request was refused on your computer.';

  @override
  String get pairExpired =>
      'This code has expired. Show a new one on your computer.';

  @override
  String get pairProblemInvalidCode =>
      'This code is not valid any more. Show a new one on your computer.';

  @override
  String get pairProblemRateLimited =>
      'Too many attempts. Wait a few minutes and try again.';

  @override
  String get pairProblemNetwork =>
      'Could not reach the instance. Check the address, and that the phone can reach it (same network for a LAN address).';

  @override
  String get pairProblemCollected =>
      'This pairing was already completed. Show a new code on your computer.';

  @override
  String get pairProblemUnexpected =>
      'The instance answered something unexpected. Is the address an e-drive instance?';

  @override
  String get pairRevoked =>
      'This phone is no longer paired with the instance. Pair it again to continue.';

  @override
  String get manualTitle => 'Enter the address by hand';

  @override
  String get manualAddressLabel => 'Instance address';

  @override
  String get manualAddressHint => 'https://drive.example.org';

  @override
  String get manualCodeLabel => 'Pairing code';

  @override
  String get manualCodeHelp =>
      'Shown under the QR code in the Add a phone dialog of the web interface.';

  @override
  String get manualSubmit => 'Pair';

  @override
  String get manualInvalid => 'Check the address and the code.';

  @override
  String get navHome => 'Home';

  @override
  String get navPhotos => 'Photos';

  @override
  String get navUploads => 'Uploads';

  @override
  String get navAccount => 'Account';

  @override
  String homeConnected(String host) {
    return 'Connected to $host';
  }

  @override
  String get comingSoon => 'Coming soon.';

  @override
  String get accountInstance => 'Instance';

  @override
  String get accountUnpair => 'Unpair this phone';

  @override
  String get unpairConfirmTitle => 'Unpair this phone?';

  @override
  String get unpairConfirmBody =>
      'The phone is removed from your instance and forgets its credentials. You can pair it again with a new code.';

  @override
  String get unpairConfirm => 'Unpair';

  @override
  String get unpairFailedTitle => 'Instance unreachable';

  @override
  String get unpairFailedBody =>
      'The phone could not be removed from the instance. If you unpair anyway, it stays listed under Settings › Sessions & devices until you remove it there.';

  @override
  String get unpairAnyway => 'Unpair anyway';

  @override
  String get accountBackup => 'Photo backup';

  @override
  String get backupTitle => 'Photo backup';

  @override
  String get backupSwitch => 'Back up photos and videos';

  @override
  String get backupSwitchSubtitle =>
      'Copies the new pictures and videos of the selected folders to your instance.';

  @override
  String get backupPermissionDenied =>
      'e-drive needs access to your photos and videos. Allow it in the phone settings.';

  @override
  String get backupLimitedAccess =>
      'e-drive only sees the photos you selected. Allow access to all photos to back up everything.';

  @override
  String get backupOpenSettings => 'Open settings';

  @override
  String get backupDestinationSection => 'Destination';

  @override
  String get backupDefaultSpace => 'Default space';

  @override
  String get backupChooseSpace => 'Choose a space';

  @override
  String get backupSpacesFailed =>
      'Could not load the spaces of your instance.';

  @override
  String backupDefaultPathHint(String device) {
    return 'Folders go to Phone/$device/<folder name> unless you choose another destination for them.';
  }

  @override
  String get backupFoldersSection => 'Folders on this phone';

  @override
  String get backupNoFolders => 'No pictures or videos found.';

  @override
  String backupFolderCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count items',
      one: '1 item',
    );
    return '$_temp0';
  }

  @override
  String backupFolderTo(int count, String destination) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count items',
      one: '1 item',
    );
    return '$_temp0 · to $destination';
  }

  @override
  String backupFolderNeedsSpace(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count items',
      one: '1 item',
    );
    return '$_temp0 · choose a space first';
  }

  @override
  String get backupEditDestination => 'Destination of this folder';

  @override
  String backupDestinationDialogTitle(String folder) {
    return 'Destination of $folder';
  }

  @override
  String get backupDestinationSpace => 'Space';

  @override
  String get backupDestinationPath => 'Folder in the space';

  @override
  String get backupDestinationUseDefault => 'Use the default';

  @override
  String get backupSave => 'Save';

  @override
  String get backupConditionsSection => 'Conditions';

  @override
  String get backupWifiOnly => 'Wi-Fi only';

  @override
  String get backupWifiOnlySubtitle => 'Do not use mobile data.';

  @override
  String get backupChargingOnly => 'Only while charging';

  @override
  String get backupIncludeVideos => 'Include videos';

  @override
  String get backupBatteryWarningTitle =>
      'Battery optimisation may pause the backup';

  @override
  String get backupBatteryWarningBody =>
      'Android can stop background work to save power. Allow e-drive to run in the background so the backup keeps going.';

  @override
  String get backupBatteryAllow => 'Allow background activity';

  @override
  String get backupChannelName => 'Photo backup';

  @override
  String get backupNotificationTitle => 'Backing up photos';

  @override
  String get backupNotificationStarting => 'Starting…';

  @override
  String backupNotificationProgress(int done, int total) {
    return 'Backing up $done of $total';
  }

  @override
  String get uploadsSettings => 'Backup settings';

  @override
  String get uploadsBackUpNow => 'Back up now';

  @override
  String get uploadsStateOff => 'Backup is off';

  @override
  String get uploadsStateRunning => 'Backing up…';

  @override
  String get uploadsStateWaitingWifi => 'Waiting for Wi-Fi';

  @override
  String get uploadsStateWaitingCharging => 'Waiting for the charger';

  @override
  String get uploadsStateWaitingWifiCharging =>
      'Waiting for Wi-Fi and the charger';

  @override
  String get uploadsStateWaiting => 'Waiting for the network';

  @override
  String get uploadsStateIdle => 'Everything is backed up';

  @override
  String uploadsStateReady(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count files to back up',
      one: '1 file to back up',
    );
    return '$_temp0';
  }

  @override
  String get uploadsStateFirstRun => 'Waiting for the first backup run';

  @override
  String get uploadsProblemNoAccess =>
      'e-drive has no access to your photos. Allow it in the phone settings.';

  @override
  String get uploadsProblemNoDestination =>
      'Some selected folders have no destination space.';

  @override
  String get uploadsProblemOffline =>
      'The instance could not be reached. The backup will try again.';

  @override
  String uploadsLastRun(String time) {
    return 'Last run: $time';
  }

  @override
  String get uploadsNeverRun => 'No run yet';

  @override
  String uploadsSummary(int done, int duplicates, int pending, int failed) {
    return '$done backed up · $duplicates already present · $pending waiting · $failed failed';
  }

  @override
  String get uploadsQueue => 'Queue';

  @override
  String get uploadsQueueEmpty => 'Nothing is waiting.';

  @override
  String get uploadsRetry => 'Retry';

  @override
  String get uploadsRetryFailed => 'Retry failed files';

  @override
  String uploadsFileFailed(String error) {
    return 'Failed: $error';
  }

  @override
  String get uploadsFileWaiting => 'Waiting';

  @override
  String get uploadsFilePreparing => 'Reading the file…';

  @override
  String get uploadsFileQueued => 'Ready to upload';

  @override
  String get uploadsFileDone => 'Backed up';

  @override
  String get uploadsFileDuplicate => 'Already on your instance';

  @override
  String get uploadsRecent => 'Recent';

  @override
  String get uploadsAlreadyPresent => 'Already on your instance';

  @override
  String get uploadsFileHashing => 'Checking with your instance…';

  @override
  String uploadsFilePercent(int percent) {
    return '$percent %';
  }
}
