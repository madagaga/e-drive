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
  String get accountBackup => 'Sauvegarde du téléphone';

  @override
  String get backupTitle => 'Sauvegarde du téléphone';

  @override
  String get backupSwitch => 'Sauvegarder ce téléphone';

  @override
  String get backupSwitchSubtitle =>
      'Copie les nouveaux fichiers des dossiers choisis vers votre instance.';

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
  String get backupDefaultSpace => 'Destination par défaut';

  @override
  String get backupToSortHint =>
      'Les fichiers arrivent tous ensemble dans « À ranger », sans sous-dossier, et vous les classez plus tard.';

  @override
  String get backupToSortOff =>
      'Activez-le d\'abord dans les réglages de votre instance.';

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
  String get backupFoldersSection => 'Photos et vidéos';

  @override
  String get backupNoFolders => 'Aucune photo ni vidéo trouvée.';

  @override
  String get backupFoldersNeedAccess =>
      'Vos dossiers apparaissent ici une fois la sauvegarde activée et l\'accès aux photos autorisé.';

  @override
  String backupFolderCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '$count élément',
    );
    return '$_temp0';
  }

  @override
  String backupFolderTo(int count, String destination) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '$count élément',
    );
    return '$_temp0 · vers $destination';
  }

  @override
  String backupFolderNeedsSpace(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '$count élément',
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
  String get backupFileFoldersSection => 'Autres dossiers';

  @override
  String get backupFileFoldersHint =>
      'Documents, téléchargements, musique : tous les fichiers des dossiers que vous ajoutez, sous-dossiers compris.';

  @override
  String get backupAddFolder => 'Ajouter un dossier';

  @override
  String get backupRemoveFolder => 'Retirer de la liste';

  @override
  String backupFileFolderTo(String destination) {
    return 'vers $destination';
  }

  @override
  String backupFolderOverlap(String folder, String other) {
    return '$folder n\'a pas été ajouté : il recoupe $other, déjà dans la liste.';
  }

  @override
  String get backupPhoneStorage => 'Stockage du téléphone';

  @override
  String get backupNoSubfolders => 'Aucun dossier à l\'intérieur.';

  @override
  String get backupFilesAccessTitle => 'Accès à vos fichiers';

  @override
  String get backupFilesAccessBody =>
      'Android n\'ouvre les dossiers comme Téléchargements qu\'aux applications autorisées à accéder à tous les fichiers. e-drive ne lit que les dossiers que vous ajoutez, et ne modifie ni ne supprime jamais un fichier.';

  @override
  String get uploadsProblemNoFilesAccess =>
      'e-drive ne peut pas lire vos autres dossiers. Autorisez l\'accès à tous les fichiers dans les réglages du téléphone.';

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
  String get backupChannelName => 'Sauvegarde du téléphone';

  @override
  String get backupNotificationTitle => 'Sauvegarde du téléphone';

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
      one: '$count fichier à sauvegarder',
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
  String get uploadsProblemToSortClosed =>
      '« À ranger » est désactivé ou indisponible sur votre instance. Les fichiers attendent : activez-le, ou choisissez une autre destination.';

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
  String get uploadsFileDeleted => 'Supprimé sur votre instance, pas renvoyé';

  @override
  String get uploadsDeletedSection => 'Supprimés sur votre instance';

  @override
  String uploadsDeletedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count supprimés sur l\'instance',
      one: '$count supprimé sur l\'instance',
    );
    return '$_temp0';
  }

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

  @override
  String get searchHint => 'Rechercher dans e-drive';

  @override
  String get search => 'Rechercher';

  @override
  String get searchPrompt =>
      'Saisissez le nom d\'un fichier, ou des mots qu\'il contient.';

  @override
  String get searchEmpty => 'Aucun résultat.';

  @override
  String get homeRecent => 'Récents';

  @override
  String get seeAll => 'Tout voir';

  @override
  String get homeRecentEmpty => 'Aucun fichier récent.';

  @override
  String get homeCategories => 'Catégories';

  @override
  String get homeCollections => 'Collections';

  @override
  String get homeSpaces => 'Espaces';

  @override
  String get homeNoSpaces => 'Aucun espace sur cette instance.';

  @override
  String homeItems(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '$count élément',
    );
    return '$_temp0';
  }

  @override
  String spaceUsage(int count, String size) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count fichiers',
      one: '$count fichier',
    );
    return '$_temp0 · $size';
  }

  @override
  String get spaceOffline => 'Hors ligne';

  @override
  String get spaceSuspended => 'Suspendu';

  @override
  String get catImages => 'Images';

  @override
  String get catVideos => 'Vidéos';

  @override
  String get catDocuments => 'Documents';

  @override
  String get catAudio => 'Audio';

  @override
  String get catArchives => 'Archives';

  @override
  String get catOther => 'Autres';

  @override
  String get collFavorites => 'Favoris';

  @override
  String get collInbox => 'À ranger';

  @override
  String get collAlbums => 'Albums';

  @override
  String get collLinks => 'Liens partagés';

  @override
  String get tabAll => 'Toutes';

  @override
  String get viewList => 'Afficher en liste';

  @override
  String get viewGrid => 'Afficher en grille';

  @override
  String get today => 'Aujourd\'hui';

  @override
  String get yesterday => 'Hier';

  @override
  String get emptyHere => 'Rien ici.';

  @override
  String get emptyPhotos => 'Aucune photo ni vidéo pour le moment.';

  @override
  String get jumpToDate => 'Aller à un mois';

  @override
  String jumpedTo(String date) {
    return 'À partir de $date';
  }

  @override
  String get backToLatest => 'Revenir aux plus récentes';

  @override
  String get errorOffline =>
      'Impossible de joindre votre instance. Vérifiez la connexion.';

  @override
  String get errorServer => 'Votre instance a répondu par une erreur.';

  @override
  String get errorNotFound => 'Ceci n\'existe plus sur votre instance.';

  @override
  String get retry => 'Réessayer';

  @override
  String get skippedOffline =>
      'Les espaces hors ligne ou suspendus ne sont pas inclus.';

  @override
  String albumCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments',
      one: '$count élément',
    );
    return '$_temp0';
  }

  @override
  String get noAlbums => 'Aucun album pour le moment.';

  @override
  String get noLinks => 'Aucun lien partagé.';

  @override
  String linkExpires(String date) {
    return 'Expire le $date';
  }

  @override
  String get linkActive => 'Actif';

  @override
  String get linkExpired => 'Expiré';

  @override
  String get linkRevoked => 'Révoqué';

  @override
  String get linkExhausted => 'Limite de téléchargements atteinte';

  @override
  String get linkBroken => 'Le fichier a disparu';

  @override
  String get linkConsumed => 'Déjà utilisé';

  @override
  String get download => 'Télécharger';

  @override
  String get info => 'Informations';

  @override
  String get infoName => 'Nom';

  @override
  String get infoSize => 'Taille';

  @override
  String get infoDate => 'Date';

  @override
  String get infoFolder => 'Dossier';

  @override
  String get infoSpace => 'Espace';

  @override
  String get infoCamera => 'Appareil';

  @override
  String get infoDimensions => 'Dimensions';

  @override
  String viewerPosition(int index, int total) {
    return '$index sur $total';
  }

  @override
  String get viewerNoPreview =>
      'Aucun aperçu n\'est disponible pour ce fichier.';

  @override
  String get viewerVideoFailed =>
      'Cette vidéo ne peut pas être lue ici. Vous pouvez la télécharger.';

  @override
  String get play => 'Lecture';

  @override
  String get pause => 'Pause';

  @override
  String get downloadWaiting => 'En attente';

  @override
  String downloadProgress(String done, String total) {
    return '$done sur $total';
  }

  @override
  String get downloadDone => 'Téléchargé';

  @override
  String get downloadFailed => 'Échec du téléchargement';

  @override
  String downloadMore(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count autres',
      one: '$count autre',
    );
    return '$_temp0';
  }

  @override
  String get downloadOpen => 'Ouvrir';

  @override
  String get downloadShare => 'Partager';

  @override
  String get downloadNoApp =>
      'Aucune application du téléphone ne peut ouvrir ce fichier.';

  @override
  String get cancel => 'Annuler';

  @override
  String get dismiss => 'Fermer';

  @override
  String get favorite => 'Favori';

  @override
  String sizeB(String n) {
    return '$n o';
  }

  @override
  String sizeKB(String n) {
    return '$n Ko';
  }

  @override
  String sizeMB(String n) {
    return '$n Mo';
  }

  @override
  String sizeGB(String n) {
    return '$n Go';
  }

  @override
  String sizeTB(String n) {
    return '$n To';
  }

  @override
  String get shareTitle => 'Envoyer vers e-drive';

  @override
  String get shareDestination => 'Destination';

  @override
  String get shareDefaultDestination => 'Destination des fichiers partagés';

  @override
  String get shareAutomatic => 'Automatique';

  @override
  String get shareAutomaticHint =>
      '« À ranger » si votre instance l\'a activé, sinon l\'espace par défaut de la sauvegarde.';

  @override
  String get shareLooking => 'Recherche de la destination…';

  @override
  String get shareChooseDestination => 'Choisissez où envoyer';

  @override
  String get shareChooseFolder => 'Choisir ce dossier';

  @override
  String get shareSend => 'Envoyer';

  @override
  String get shareNothing => 'Il n\'y a aucun fichier à envoyer.';

  @override
  String shareRefused(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count éléments ne peuvent pas être envoyés.',
      one: '$count élément ne peut pas être envoyé.',
    );
    return '$_temp0';
  }

  @override
  String shareCopying(int index, int total) {
    return 'Préparation du fichier $index sur $total…';
  }

  @override
  String get shareNoSpace =>
      'Pas assez de place sur le téléphone pour préparer ces fichiers.';

  @override
  String get shareUnreadable =>
      'Un fichier n\'a pas pu être lu. Partagez-le de nouveau depuis l\'autre application.';

  @override
  String get shareUnexpected =>
      'Les fichiers n\'ont pas pu être préparés. Réessayez.';

  @override
  String get shareNotPaired =>
      'Ce téléphone n\'est associé à aucune instance. Associez-le d\'abord, puis partagez les fichiers de nouveau.';

  @override
  String get shareChannelName => 'Fichiers partagés';

  @override
  String get shareNotificationTitle => 'Envoi vers e-drive';

  @override
  String shareNotificationProgress(int done, int total) {
    return 'Envoi du fichier $done sur $total';
  }

  @override
  String get uploadsShared => 'Partagés avec e-drive';

  @override
  String get uploadsShareDone => 'Envoyé';

  @override
  String get uploadsShareFailedDestination =>
      'Échec : la destination n\'accepte pas de fichiers';

  @override
  String get uploadsShareFailedTooLarge =>
      'Échec : fichier trop volumineux pour l\'instance';

  @override
  String get uploadsShareFailedRejected => 'Échec : refusé par l\'instance';

  @override
  String get uploadsShareFailedMissing =>
      'Échec : le fichier ne peut plus être lu';

  @override
  String get uploadsShareRemove => 'Retirer';

  @override
  String get uploadsStateRetrying => 'Nouvel essai sous peu';

  @override
  String spaceFree(String free, String total) {
    return '$free libres sur $total';
  }

  @override
  String get accountConnected => 'Connecté';

  @override
  String get accountUnreachable => 'Injoignable';

  @override
  String get accountChecking => 'Vérification…';

  @override
  String get accountApp => 'Application';

  @override
  String get accountSecurity => 'Sécurité';

  @override
  String get accountAbout => 'Version et mises à jour';

  @override
  String get accountAppearance => 'Apparence';

  @override
  String get themeSystem => 'Comme le téléphone';

  @override
  String get themeLight => 'Clair';

  @override
  String get themeDark => 'Sombre';

  @override
  String get accountCache => 'Cache des miniatures';

  @override
  String get accountClear => 'Vider';

  @override
  String get accountNotifications => 'Notifications';

  @override
  String get accountNotificationsHint =>
      'Ouvre les réglages de notification du téléphone';

  @override
  String get accountLock => 'Verrouillage de l\'application';

  @override
  String get accountLockHint =>
      'Empreinte, visage ou verrouillage de l\'écran pour ouvrir l\'application, sans aperçu ni capture d\'écran. Cela protège seulement l\'accès à l\'application : rien n\'est chiffré, ni sur le téléphone ni sur l\'instance.';

  @override
  String accountVersion(String version) {
    return 'e-drive $version';
  }

  @override
  String get accountLicences => 'Licences open source';

  @override
  String get lockTitle => 'e-drive est verrouillé';

  @override
  String get lockUnlock => 'Déverrouiller';

  @override
  String get lockPromptTitle => 'Confirmez votre identité';

  @override
  String get lockPromptHint => 'Empreinte, visage ou verrouillage de l\'écran';

  @override
  String get lockReason => 'Déverrouiller e-drive';

  @override
  String get lockEnableReason => 'Activer le verrouillage de l\'application';

  @override
  String get lockDisableReason =>
      'Désactiver le verrouillage de l\'application';

  @override
  String get lockNeedsScreenLock =>
      'Définissez d\'abord un verrouillage de l\'écran sur le téléphone.';

  @override
  String get lockGoneTitle => 'Ce téléphone n\'a plus de verrouillage d\'écran';

  @override
  String get lockGoneBody =>
      'Le verrouillage de l\'application s\'appuie dessus, il va donc être désactivé. Redéfinissez un verrouillage d\'écran, puis réactivez celui de l\'application dans Compte.';

  @override
  String get lockContinue => 'Désactiver et continuer';

  @override
  String get updateTitle => 'Mise à jour';

  @override
  String updateTo(String version) {
    return 'Mettre à jour vers $version';
  }

  @override
  String updateExplain(String version, String size) {
    return 'La version $version ($size) est téléchargée depuis votre instance, puis Android vous demande de l\'installer.';
  }

  @override
  String get updateStart => 'Télécharger et installer';

  @override
  String get updateAllow =>
      'Autorisez e-drive à installer des applications dans les réglages du téléphone, puis revenez.';

  @override
  String get updateNone =>
      'Votre instance n\'a pas de version plus récente à proposer. Adressez-vous à la personne qui la gère.';

  @override
  String get updateNoSpace => 'Pas assez de place sur le téléphone.';

  @override
  String get updateNetwork =>
      'Le téléchargement a échoué. Vérifiez la connexion.';

  @override
  String get updateCorrupted =>
      'Le fichier téléchargé n\'est pas celui que votre instance a annoncé. Il a été supprimé.';

  @override
  String get updateWrongPackage =>
      'Le fichier téléchargé n\'est pas e-drive. Il a été supprimé.';

  @override
  String get updateWrongSignature =>
      'Cette mise à jour est signée avec une autre clé que l\'application installée : Android ne peut pas l\'installer par-dessus. Désinstallez e-drive, installez la nouvelle version, puis associez de nouveau le téléphone.';

  @override
  String get updateNotNewer =>
      'L\'application téléchargée n\'est pas plus récente que celle installée.';

  @override
  String get updateUnreadable => 'Impossible d\'ouvrir la mise à jour.';

  @override
  String get tooOldTitle => 'Mise à jour nécessaire';

  @override
  String tooOldBody(String installed, String minimum) {
    return 'Cette application ($installed) est trop ancienne pour votre instance, qui demande la version $minimum ou plus récente. La sauvegarde des photos conserve sa file d\'attente.';
  }

  @override
  String get tooOldCheckAgain => 'Vérifier à nouveau';

  @override
  String get uploadsStateIdleDeleted =>
      'Sauvegardé, sauf ce que vous avez supprimé sur l\'instance';

  @override
  String get sortOneByOne => 'Trier un par un';

  @override
  String sortPosition(int index, int total) {
    return '$index sur $total';
  }

  @override
  String get sortLeave => 'Quitter';

  @override
  String get sortRecent => 'Envoyer dans :';

  @override
  String get sortKeep => 'Laisser ici';

  @override
  String get sortDelete => 'Supprimer';

  @override
  String get sortAccept => 'Accepter';

  @override
  String get sortElsewhere => 'Ailleurs…';

  @override
  String get sortChooseFolder => 'Choisir un dossier';

  @override
  String get sortPrevious => 'Précédent';

  @override
  String get sortSkip => 'Passer';

  @override
  String get sortNext => 'Suivant';

  @override
  String get sortUndo => 'Annuler';

  @override
  String get sortUndoLast => 'Annuler le dernier';

  @override
  String sortSortedTo(String path) {
    return 'Trié : $path';
  }

  @override
  String sortMovingTo(String space) {
    return 'Déplacement vers $space…';
  }

  @override
  String get sortStays => 'Reste où il est';

  @override
  String get sortInTrash => 'Dans la corbeille';

  @override
  String sortFailed(String name, String error) {
    return '« $name » : $error';
  }

  @override
  String get sortNothing => 'Rien à ranger';

  @override
  String get sortNoSuggestion => 'Aucune suggestion';

  @override
  String get sortNewFolder => 'nouveau dossier';

  @override
  String sortDestinationIn(String path, String space) {
    return '$path · $space';
  }

  @override
  String sortUnit(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Dossier · $count éléments',
      one: 'Dossier · $count élément',
    );
    return '$_temp0';
  }

  @override
  String get sortReadOnly =>
      'Cet espace est en lecture seule : ses fichiers ne peuvent pas être déplacés.';

  @override
  String get sortUpdateInstance =>
      'Mettez votre instance à jour pour trier depuis le téléphone.';

  @override
  String get sortDoneTitle => 'Vous avez tout passé en revue';

  @override
  String sortCountSorted(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count triés',
      one: '$count trié',
    );
    return '$_temp0';
  }

  @override
  String sortCountDeleted(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count supprimés',
      one: '$count supprimé',
    );
    return '$_temp0';
  }

  @override
  String sortCountLeft(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count laissés ici',
      one: '$count laissé ici',
    );
    return '$_temp0';
  }

  @override
  String sortCountSkipped(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count passés',
      one: '$count passé',
    );
    return '$_temp0';
  }

  @override
  String get sortAgain => 'Revoir ceux que j\'ai passés';

  @override
  String get sortFinish => 'Retour à la liste';

  @override
  String sortReasonJournal(int count, String path) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count fichiers similaires ont été déplacés vers $path',
      one: '$count fichier similaire a été déplacé vers $path',
    );
    return '$_temp0';
  }

  @override
  String sortReasonRule(String rule) {
    return 'Règle « $rule »';
  }

  @override
  String sortReasonFolderName(String folder) {
    return 'Le nom du fichier correspond au dossier « $folder »';
  }
}
