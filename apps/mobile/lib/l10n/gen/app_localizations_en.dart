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
  String get accountBackup => 'Phone backup';

  @override
  String get backupTitle => 'Phone backup';

  @override
  String get backupSwitch => 'Back up this phone';

  @override
  String get backupSwitchSubtitle =>
      'Copies the new files of the selected folders to your instance.';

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
  String get backupDefaultSpace => 'Default destination';

  @override
  String get backupToSortHint =>
      'Files arrive together in \"To sort\", without subfolders, for you to file later.';

  @override
  String get backupToSortOff =>
      'Turn it on first in the settings of your instance.';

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
  String get backupFoldersSection => 'Photos and videos';

  @override
  String get backupNoFolders => 'No pictures or videos found.';

  @override
  String get backupFoldersNeedAccess =>
      'Your folders appear here once the backup is on and e-drive may read your photos.';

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
  String get backupFileFoldersSection => 'Other folders';

  @override
  String get backupFileFoldersHint =>
      'Documents, downloads, music: every file of the folders you add, subfolders included.';

  @override
  String get backupAddFolder => 'Add a folder';

  @override
  String get backupRemoveFolder => 'Remove from the list';

  @override
  String backupFileFolderTo(String destination) {
    return 'to $destination';
  }

  @override
  String backupFolderOverlap(String folder, String other) {
    return '$folder was not added: it overlaps $other, which is already in the list.';
  }

  @override
  String get backupPhoneStorage => 'Phone storage';

  @override
  String get backupNoSubfolders => 'No folder inside.';

  @override
  String get backupFilesAccessTitle => 'Access to your files';

  @override
  String get backupFilesAccessBody =>
      'Android only opens folders such as Downloads to apps allowed to access all files. e-drive reads the folders you add and nothing else, and never changes or deletes a file.';

  @override
  String get uploadsProblemNoFilesAccess =>
      'e-drive may not read your other folders. Allow the access to all files in the phone settings.';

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
  String get backupChannelName => 'Phone backup';

  @override
  String get backupNotificationTitle => 'Backing up this phone';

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
  String get uploadsProblemToSortClosed =>
      '\"To sort\" is off or not available on your instance. The files wait: turn it on, or choose another destination.';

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
  String get uploadsFileDeleted => 'Deleted on your instance, not sent again';

  @override
  String get uploadsDeletedSection => 'Deleted on your instance';

  @override
  String uploadsDeletedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count deleted on the instance',
      one: '1 deleted on the instance',
    );
    return '$_temp0';
  }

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

  @override
  String get searchHint => 'Search e-drive';

  @override
  String get search => 'Search';

  @override
  String get searchPrompt => 'Type the name of a file, or words it contains.';

  @override
  String get searchEmpty => 'Nothing found.';

  @override
  String get homeRecent => 'Recent';

  @override
  String get seeAll => 'See all';

  @override
  String get homeRecentEmpty => 'No recent files.';

  @override
  String get homeCategories => 'Categories';

  @override
  String get homeCollections => 'Collections';

  @override
  String get homeSpaces => 'Spaces';

  @override
  String get homeNoSpaces => 'No space on this instance yet.';

  @override
  String homeItems(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count items',
      one: '1 item',
    );
    return '$_temp0';
  }

  @override
  String spaceUsage(int count, String size) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count files',
      one: '1 file',
    );
    return '$_temp0 · $size';
  }

  @override
  String get spaceOffline => 'Offline';

  @override
  String get spaceSuspended => 'Suspended';

  @override
  String get catImages => 'Images';

  @override
  String get catVideos => 'Videos';

  @override
  String get catDocuments => 'Documents';

  @override
  String get catAudio => 'Audio';

  @override
  String get catArchives => 'Archives';

  @override
  String get catOther => 'Other';

  @override
  String get collFavorites => 'Favourites';

  @override
  String get collInbox => 'To sort';

  @override
  String get collAlbums => 'Albums';

  @override
  String get collLinks => 'Shared links';

  @override
  String get tabAll => 'All';

  @override
  String get viewList => 'Show as a list';

  @override
  String get viewGrid => 'Show as a grid';

  @override
  String get today => 'Today';

  @override
  String get yesterday => 'Yesterday';

  @override
  String get emptyHere => 'Nothing here.';

  @override
  String get emptyPhotos => 'No photos or videos yet.';

  @override
  String get jumpToDate => 'Go to a month';

  @override
  String jumpedTo(String date) {
    return 'From $date';
  }

  @override
  String get backToLatest => 'Back to the latest';

  @override
  String get errorOffline =>
      'Could not reach your instance. Check the connection.';

  @override
  String get errorServer => 'Your instance answered with an error.';

  @override
  String get errorNotFound => 'This no longer exists on your instance.';

  @override
  String get retry => 'Retry';

  @override
  String get skippedOffline => 'Offline or suspended spaces are not included.';

  @override
  String albumCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count items',
      one: '1 item',
    );
    return '$_temp0';
  }

  @override
  String get noAlbums => 'No album yet.';

  @override
  String get noLinks => 'No shared link.';

  @override
  String linkExpires(String date) {
    return 'Expires $date';
  }

  @override
  String get linkActive => 'Active';

  @override
  String get linkExpired => 'Expired';

  @override
  String get linkRevoked => 'Revoked';

  @override
  String get linkExhausted => 'Download limit reached';

  @override
  String get linkBroken => 'The file is gone';

  @override
  String get linkConsumed => 'Already used';

  @override
  String get download => 'Download';

  @override
  String get info => 'Information';

  @override
  String get infoName => 'Name';

  @override
  String get infoSize => 'Size';

  @override
  String get infoDate => 'Date';

  @override
  String get infoFolder => 'Folder';

  @override
  String get infoSpace => 'Space';

  @override
  String get infoCamera => 'Camera';

  @override
  String get infoDimensions => 'Dimensions';

  @override
  String viewerPosition(int index, int total) {
    return '$index of $total';
  }

  @override
  String get viewerNoPreview => 'No preview is available for this file.';

  @override
  String get viewerVideoFailed =>
      'This video cannot be played here. You can download it.';

  @override
  String get play => 'Play';

  @override
  String get pause => 'Pause';

  @override
  String get downloadWaiting => 'Waiting';

  @override
  String downloadProgress(String done, String total) {
    return '$done of $total';
  }

  @override
  String get downloadDone => 'Downloaded';

  @override
  String get downloadFailed => 'Download failed';

  @override
  String downloadMore(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count more',
      one: '1 more',
    );
    return '$_temp0';
  }

  @override
  String get downloadOpen => 'Open';

  @override
  String get downloadShare => 'Share';

  @override
  String get downloadNoApp => 'No app on this phone can open this file.';

  @override
  String get cancel => 'Cancel';

  @override
  String get dismiss => 'Dismiss';

  @override
  String get favorite => 'Favourite';

  @override
  String sizeB(String n) {
    return '$n B';
  }

  @override
  String sizeKB(String n) {
    return '$n KB';
  }

  @override
  String sizeMB(String n) {
    return '$n MB';
  }

  @override
  String sizeGB(String n) {
    return '$n GB';
  }

  @override
  String sizeTB(String n) {
    return '$n TB';
  }

  @override
  String get shareTitle => 'Send to e-drive';

  @override
  String get shareDestination => 'Destination';

  @override
  String get shareDefaultDestination => 'Destination of shared files';

  @override
  String get shareAutomatic => 'Automatic';

  @override
  String get shareAutomaticHint =>
      '\"To sort\" when your instance has it, else the default space of the backup.';

  @override
  String get shareLooking => 'Looking for the destination…';

  @override
  String get shareChooseDestination => 'Choose where to send';

  @override
  String get shareChooseFolder => 'Choose this folder';

  @override
  String get shareSend => 'Send';

  @override
  String get shareNothing => 'There is no file to send.';

  @override
  String shareRefused(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count items cannot be sent.',
      one: '1 item cannot be sent.',
    );
    return '$_temp0';
  }

  @override
  String shareCopying(int index, int total) {
    return 'Preparing file $index of $total…';
  }

  @override
  String get shareNoSpace =>
      'Not enough free space on the phone to prepare these files.';

  @override
  String get shareUnreadable =>
      'A file could not be read. Share it again from the other app.';

  @override
  String get shareUnexpected => 'The files could not be prepared. Try again.';

  @override
  String get shareNotPaired =>
      'This phone is not paired with an instance. Pair it first, then share the files again.';

  @override
  String get shareChannelName => 'Shared files';

  @override
  String get shareNotificationTitle => 'Sending to e-drive';

  @override
  String shareNotificationProgress(int done, int total) {
    return 'Sending file $done of $total';
  }

  @override
  String get uploadsShared => 'Shared with e-drive';

  @override
  String get uploadsShareDone => 'Sent';

  @override
  String get uploadsShareFailedDestination =>
      'Failed: the destination does not accept files';

  @override
  String get uploadsShareFailedTooLarge =>
      'Failed: the file is too large for the instance';

  @override
  String get uploadsShareFailedRejected => 'Failed: refused by the instance';

  @override
  String get uploadsShareFailedMissing =>
      'Failed: the file cannot be read any more';

  @override
  String get uploadsShareRemove => 'Remove';

  @override
  String get uploadsStateRetrying => 'Will try again shortly';

  @override
  String spaceFree(String free, String total) {
    return '$free free of $total';
  }

  @override
  String get accountConnected => 'Connected';

  @override
  String get accountUnreachable => 'Unreachable';

  @override
  String get accountChecking => 'Checking…';

  @override
  String get accountApp => 'App';

  @override
  String get accountSecurity => 'Security';

  @override
  String get accountAbout => 'Version and updates';

  @override
  String get accountAppearance => 'Appearance';

  @override
  String get themeSystem => 'Same as the phone';

  @override
  String get themeLight => 'Light';

  @override
  String get themeDark => 'Dark';

  @override
  String get accountCache => 'Thumbnail cache';

  @override
  String get accountClear => 'Clear';

  @override
  String get accountNotifications => 'Notifications';

  @override
  String get accountNotificationsHint =>
      'Opens the notification settings of the phone';

  @override
  String get accountLock => 'App lock';

  @override
  String get accountLockHint =>
      'Fingerprint, face or screen lock to open the app, with no preview or screenshot of it. It protects access to the app only: it encrypts nothing, on the phone or on the instance.';

  @override
  String accountVersion(String version) {
    return 'e-drive $version';
  }

  @override
  String get accountLicences => 'Open-source licences';

  @override
  String get lockTitle => 'e-drive is locked';

  @override
  String get lockUnlock => 'Unlock';

  @override
  String get lockPromptTitle => 'Confirm it is you';

  @override
  String get lockPromptHint => 'Fingerprint, face or screen lock';

  @override
  String get lockReason => 'Unlock e-drive';

  @override
  String get lockEnableReason => 'Turn on the app lock';

  @override
  String get lockDisableReason => 'Turn off the app lock';

  @override
  String get lockNeedsScreenLock => 'Set a screen lock on the phone first.';

  @override
  String get lockGoneTitle => 'This phone has no screen lock any more';

  @override
  String get lockGoneBody =>
      'The app lock relies on it, so it will be turned off. Set a screen lock again, then turn the app lock back on in Account.';

  @override
  String get lockContinue => 'Turn off and continue';

  @override
  String get updateTitle => 'Update';

  @override
  String updateTo(String version) {
    return 'Update to $version';
  }

  @override
  String updateExplain(String version, String size) {
    return 'Version $version ($size) is downloaded from your instance, then Android asks you to install it.';
  }

  @override
  String get updateStart => 'Download and install';

  @override
  String get updateAllow =>
      'Allow e-drive to install apps in the phone settings, then come back.';

  @override
  String get updateNone =>
      'Your instance has no newer app to offer. Ask whoever runs it.';

  @override
  String get updateNoSpace => 'Not enough free space on the phone.';

  @override
  String get updateNetwork => 'The download failed. Check the connection.';

  @override
  String get updateCorrupted =>
      'The downloaded file is not the one your instance announced. It was deleted.';

  @override
  String get updateWrongPackage =>
      'The downloaded file is not e-drive. It was deleted.';

  @override
  String get updateWrongSignature =>
      'This update is signed with another key than the installed app, so Android cannot install it over it. Uninstall e-drive, install the new version, then pair the phone again.';

  @override
  String get updateNotNewer =>
      'The downloaded app is not newer than the installed one.';

  @override
  String get updateUnreadable => 'The update could not be opened.';

  @override
  String get tooOldTitle => 'Update needed';

  @override
  String tooOldBody(String installed, String minimum) {
    return 'This app ($installed) is too old for your instance, which needs $minimum or later. The photo backup keeps its queue.';
  }

  @override
  String get tooOldCheckAgain => 'Check again';

  @override
  String get uploadsStateIdleDeleted =>
      'Backed up, except what you deleted on the instance';

  @override
  String get sortOneByOne => 'Sort one by one';

  @override
  String sortPosition(int index, int total) {
    return '$index of $total';
  }

  @override
  String get sortLeave => 'Leave';

  @override
  String get sortRecent => 'Send to:';

  @override
  String get sortKeep => 'Leave it here';

  @override
  String get sortDelete => 'Delete';

  @override
  String get sortAccept => 'Accept';

  @override
  String get sortElsewhere => 'Elsewhere…';

  @override
  String get sortChooseFolder => 'Choose a folder';

  @override
  String get sortPrevious => 'Previous';

  @override
  String get sortSkip => 'Skip';

  @override
  String get sortNext => 'Next';

  @override
  String get sortUndo => 'Undo';

  @override
  String get sortUndoLast => 'Undo the last one';

  @override
  String sortSortedTo(String path) {
    return 'Sorted: $path';
  }

  @override
  String sortMovingTo(String space) {
    return 'Moving to $space…';
  }

  @override
  String get sortStays => 'Stays where it is';

  @override
  String get sortInTrash => 'In the trash';

  @override
  String sortFailed(String name, String error) {
    return '“$name”: $error';
  }

  @override
  String get sortNothing => 'Nothing to sort';

  @override
  String get sortNoSuggestion => 'No suggestion';

  @override
  String get sortNewFolder => 'new folder';

  @override
  String sortDestinationIn(String path, String space) {
    return '$path · $space';
  }

  @override
  String sortUnit(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Folder · $count items',
      one: 'Folder · $count item',
    );
    return '$_temp0';
  }

  @override
  String get sortReadOnly =>
      'This space is read-only: its files cannot be moved.';

  @override
  String get sortUpdateInstance =>
      'Update your instance to sort from the phone.';

  @override
  String get sortDoneTitle => 'You went through everything';

  @override
  String sortCountSorted(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count sorted',
      one: '$count sorted',
    );
    return '$_temp0';
  }

  @override
  String sortCountDeleted(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count deleted',
      one: '$count deleted',
    );
    return '$_temp0';
  }

  @override
  String sortCountLeft(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count left where they are',
      one: '$count left where it is',
    );
    return '$_temp0';
  }

  @override
  String sortCountSkipped(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count skipped',
      one: '$count skipped',
    );
    return '$_temp0';
  }

  @override
  String get sortAgain => 'Go through the skipped ones';

  @override
  String get sortFinish => 'Back to the list';

  @override
  String sortReasonJournal(int count, String path) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count similar files were moved to $path',
      one: '$count similar file was moved to $path',
    );
    return '$_temp0';
  }

  @override
  String sortReasonRule(String rule) {
    return 'Rule “$rule”';
  }

  @override
  String sortReasonFolderName(String folder) {
    return 'File name matches folder “$folder”';
  }
}
