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
}
