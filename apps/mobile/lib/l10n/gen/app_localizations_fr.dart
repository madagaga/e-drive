// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for French (`fr`).
class AppLocalizationsFr extends AppLocalizations {
  AppLocalizationsFr([String locale = 'fr']) : super(locale);

  @override
  String get appTitle => 'e-drive';

  @override
  String get pairTitle => 'Associer ce téléphone';

  @override
  String get pairInstruction =>
      'Sur votre ordinateur, ouvrez e-drive › Paramètres › Sessions et appareils › Ajouter un téléphone, puis visez le QR code';

  @override
  String get pairTorch => 'Lampe torche';

  @override
  String get pairEnterByHand => 'Saisir l\'adresse à la main';

  @override
  String get pairCameraUnavailable =>
      'L\'appareil photo n\'est pas disponible. Autorisez l\'accès à la caméra dans les réglages du téléphone, ou saisissez l\'adresse à la main.';

  @override
  String get pairInvalidQr => 'Ce n\'est pas un code d\'association e-drive.';

  @override
  String pairConnecting(String host) {
    return 'Connexion à $host…';
  }

  @override
  String pairRecognised(String host, String version) {
    return 'Code reconnu · $host · e-drive $version';
  }

  @override
  String get pairWaiting => 'En attente de confirmation sur votre ordinateur…';

  @override
  String get pairCancel => 'Annuler';

  @override
  String get pairScanAgain => 'Scanner à nouveau';

  @override
  String get pairDenied => 'La demande a été refusée sur votre ordinateur.';

  @override
  String get pairExpired =>
      'Ce code a expiré. Affichez-en un nouveau sur votre ordinateur.';

  @override
  String get pairProblemInvalidCode =>
      'Ce code n\'est plus valide. Affichez-en un nouveau sur votre ordinateur.';

  @override
  String get pairProblemRateLimited =>
      'Trop de tentatives. Patientez quelques minutes et réessayez.';

  @override
  String get pairProblemNetwork =>
      'Impossible de joindre l\'instance. Vérifiez l\'adresse et que le téléphone peut l\'atteindre (même réseau pour une adresse locale).';

  @override
  String get pairProblemCollected =>
      'Cette association est déjà terminée. Affichez un nouveau code sur votre ordinateur.';

  @override
  String get pairProblemUnexpected =>
      'L\'instance a répondu de façon inattendue. Cette adresse est-elle bien celle d\'une instance e-drive ?';

  @override
  String get pairRevoked =>
      'Ce téléphone n\'est plus associé à l\'instance. Associez-le à nouveau pour continuer.';

  @override
  String get manualTitle => 'Saisir l\'adresse à la main';

  @override
  String get manualAddressLabel => 'Adresse de l\'instance';

  @override
  String get manualAddressHint => 'https://drive.exemple.org';

  @override
  String get manualCodeLabel => 'Code d\'association';

  @override
  String get manualCodeHelp =>
      'Affiché sous le QR code dans la fenêtre « Ajouter un téléphone » de l\'interface web.';

  @override
  String get manualSubmit => 'Associer';

  @override
  String get manualInvalid => 'Vérifiez l\'adresse et le code.';

  @override
  String get navHome => 'Accueil';

  @override
  String get navPhotos => 'Photos';

  @override
  String get navUploads => 'Envois';

  @override
  String get navAccount => 'Compte';

  @override
  String homeConnected(String host) {
    return 'Connecté à $host';
  }

  @override
  String get comingSoon => 'Bientôt disponible.';

  @override
  String get accountInstance => 'Instance';

  @override
  String get accountUnpair => 'Dissocier ce téléphone';

  @override
  String get unpairConfirmTitle => 'Dissocier ce téléphone ?';

  @override
  String get unpairConfirmBody =>
      'Le téléphone est retiré de votre instance et oublie ses identifiants. Vous pourrez l\'associer à nouveau avec un nouveau code.';

  @override
  String get unpairConfirm => 'Dissocier';

  @override
  String get unpairFailedTitle => 'Instance injoignable';

  @override
  String get unpairFailedBody =>
      'Le téléphone n\'a pas pu être retiré de l\'instance. Si vous le dissociez quand même, il reste listé dans Paramètres › Sessions et appareils jusqu\'à ce que vous l\'y supprimiez.';

  @override
  String get unpairAnyway => 'Dissocier quand même';
}
