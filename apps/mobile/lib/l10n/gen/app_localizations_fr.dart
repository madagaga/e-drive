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

  @override
  String get accountBackup => 'Sauvegarde des photos';

  @override
  String get backupTitle => 'Sauvegarde des photos';

  @override
  String get backupSwitch => 'Sauvegarder les photos et vidéos';

  @override
  String get backupSwitchSubtitle =>
      'Copie les nouvelles photos et vidéos des dossiers choisis vers votre instance.';

  @override
  String get backupPermissionDenied =>
      'e-drive a besoin d\'accéder à vos photos et vidéos. Autorisez-le dans les réglages du téléphone.';

  @override
  String get backupLimitedAccess =>
      'e-drive ne voit que les photos que vous avez sélectionnées. Autorisez l\'accès à toutes les photos pour tout sauvegarder.';

  @override
  String get backupOpenSettings => 'Ouvrir les réglages';

  @override
  String get backupDestinationSection => 'Destination';

  @override
  String get backupDefaultSpace => 'Espace par défaut';

  @override
  String get backupChooseSpace => 'Choisir un espace';

  @override
  String get backupSpacesFailed =>
      'Impossible de charger les espaces de votre instance.';

  @override
  String backupDefaultPathHint(String device) {
    return 'Les dossiers vont dans Phone/$device/<nom du dossier> sauf si vous choisissez une autre destination.';
  }

  @override
  String get backupFoldersSection => 'Dossiers du téléphone';

  @override
  String get backupNoFolders => 'Aucune photo ni vidéo trouvée.';

  @override
  String backupFolderCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '1 élément',
    );
    return '$_temp0';
  }

  @override
  String backupFolderTo(int count, String destination) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '1 élément',
    );
    return '$_temp0 · vers $destination';
  }

  @override
  String backupFolderNeedsSpace(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '1 élément',
    );
    return '$_temp0 · choisissez d\'abord un espace';
  }

  @override
  String get backupEditDestination => 'Destination de ce dossier';

  @override
  String backupDestinationDialogTitle(String folder) {
    return 'Destination de $folder';
  }

  @override
  String get backupDestinationSpace => 'Espace';

  @override
  String get backupDestinationPath => 'Dossier dans l\'espace';

  @override
  String get backupDestinationUseDefault => 'Utiliser la valeur par défaut';

  @override
  String get backupSave => 'Enregistrer';

  @override
  String get backupConditionsSection => 'Conditions';

  @override
  String get backupWifiOnly => 'Wi-Fi uniquement';

  @override
  String get backupWifiOnlySubtitle => 'N\'utilise pas les données mobiles.';

  @override
  String get backupChargingOnly => 'Seulement en charge';

  @override
  String get backupIncludeVideos => 'Inclure les vidéos';

  @override
  String get backupBatteryWarningTitle =>
      'L\'optimisation de la batterie peut suspendre la sauvegarde';

  @override
  String get backupBatteryWarningBody =>
      'Android peut arrêter les tâches en arrière-plan pour économiser l\'énergie. Autorisez e-drive à tourner en arrière-plan pour que la sauvegarde continue.';

  @override
  String get backupBatteryAllow => 'Autoriser l\'activité en arrière-plan';

  @override
  String get backupChannelName => 'Sauvegarde des photos';

  @override
  String get backupNotificationTitle => 'Sauvegarde des photos';

  @override
  String get backupNotificationStarting => 'Démarrage…';

  @override
  String backupNotificationProgress(int done, int total) {
    return 'Sauvegarde de $done sur $total';
  }

  @override
  String get uploadsSettings => 'Réglages de la sauvegarde';

  @override
  String get uploadsBackUpNow => 'Sauvegarder maintenant';

  @override
  String get uploadsStateOff => 'La sauvegarde est désactivée';

  @override
  String get uploadsStateRunning => 'Sauvegarde en cours…';

  @override
  String get uploadsStateWaitingWifi => 'En attente du Wi-Fi';

  @override
  String get uploadsStateWaitingCharging => 'En attente du chargeur';

  @override
  String get uploadsStateWaitingWifiCharging =>
      'En attente du Wi-Fi et du chargeur';

  @override
  String get uploadsStateWaiting => 'En attente du réseau';

  @override
  String get uploadsStateIdle => 'Tout est sauvegardé';

  @override
  String uploadsStateReady(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count fichiers à sauvegarder',
      one: '1 fichier à sauvegarder',
    );
    return '$_temp0';
  }

  @override
  String get uploadsStateFirstRun => 'En attente de la première sauvegarde';

  @override
  String get uploadsProblemNoAccess =>
      'e-drive n\'a pas accès à vos photos. Autorisez-le dans les réglages du téléphone.';

  @override
  String get uploadsProblemNoDestination =>
      'Certains dossiers choisis n\'ont pas d\'espace de destination.';

  @override
  String get uploadsProblemOffline =>
      'L\'instance est injoignable. La sauvegarde réessaiera.';

  @override
  String uploadsLastRun(String time) {
    return 'Dernière exécution : $time';
  }

  @override
  String get uploadsNeverRun => 'Aucune exécution pour l\'instant';

  @override
  String uploadsSummary(int done, int duplicates, int pending, int failed) {
    return '$done sauvegardés · $duplicates déjà présents · $pending en attente · $failed en échec';
  }

  @override
  String get uploadsQueue => 'File d\'attente';

  @override
  String get uploadsQueueEmpty => 'Rien en attente.';

  @override
  String get uploadsRetry => 'Réessayer';

  @override
  String get uploadsRetryFailed => 'Réessayer les fichiers en échec';

  @override
  String uploadsFileFailed(String error) {
    return 'Échec : $error';
  }

  @override
  String get uploadsFileWaiting => 'En attente';

  @override
  String get uploadsFilePreparing => 'Lecture du fichier…';

  @override
  String get uploadsFileQueued => 'Prêt à envoyer';

  @override
  String get uploadsFileDone => 'Sauvegardé';

  @override
  String get uploadsFileDuplicate => 'Déjà sur votre instance';

  @override
  String get uploadsRecent => 'Récents';

  @override
  String get uploadsAlreadyPresent => 'Déjà sur votre instance';

  @override
  String get uploadsFileHashing => 'Vérification auprès de votre instance…';

  @override
  String uploadsFilePercent(int percent) {
    return '$percent %';
  }
}
