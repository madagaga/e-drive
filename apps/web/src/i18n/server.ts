import { defineMessages, type Params } from '.'

// Texts that the server produces: notifications ("notif.<code>.title" / ".body"), instance alerts ("alert.<code>"),
// notes and reasons of an import report ("importNote.<code>", "importSkip.<code>", "importFailure.<code>", "importReason.<code>"), why an inbox
// destination or a duplicate to keep is suggested ("inboxReason.<code>", "dupReason.<code>"), backup and copy notes
// ("backupNote.<code>", "backupTest.<code>", "copyError.<code>"), API errors ("apiError.<code>") and
// the helper programs ("tool.<name>.enables"). The server sends a stable `code` and `params` beside its English text;
// `translateServer` uses the entry when it exists and the parameters are all there, else the English text of the
// server (an older client, a newer server, a notification recorded before codes existed).
const en = {
  // Notifications
  'notif.auth.lockout.title': 'Sign-in locked after repeated failures',
  'notif.auth.lockout.body': 'Too many failed sign-in attempts (last from {ip}). Sign-in is paused for a while.',
  'notif.backup.rsync.failed.title': 'Backup failed',
  'notif.backup.db.failed.title': 'Database copy failed',
  'notif.backup.rsync.recovered.title': 'Backup works again',
  'notif.backup.rsync.recovered.body': 'The last run succeeded after a failure.',
  'notif.backup.db.recovered.title': 'Database copy works again',
  'notif.backup.db.recovered.body': 'The last run succeeded after a failure.',
  'notif.duplicates.found.title': 'New duplicates found',
  'notif.duplicates.found.body': {
    one: '{count} new group of duplicate or similar files is waiting for review.',
    other: '{count} new groups of duplicate or similar files are waiting for review.',
  },
  'notif.import.done.title': 'Import finished',
  'notif.import.done.body': '{imported} files imported, {duplicates} duplicates skipped, {errors} errors.',
  'notif.import.failed.title': 'Import failed',
  'notif.import.canceled.title': 'Import canceled',
  'notif.import.preview.done.title': 'Import preview finished',
  'notif.import.preview.done.body': '{imported} files would be imported, {duplicates} duplicates skipped, {errors} errors.',
  'notif.import.preview.failed.title': 'Import preview failed',
  'notif.import.preview.canceled.title': 'Import preview canceled',
  'notif.space.offline.title': 'Space "{space}" went offline',
  'notif.space.online.title': 'Space "{space}" is back online',
  'notif.update.available.title': 'A new version is available',
  'notif.update.available.body': 'Version {latest} is available (current {current}).',
  'notif.federation.claimed.title': 'Share added to another e-drive',
  'notif.federation.claimed.body': '{peer} added {name} to their e-drive.',
  'notif.federation.released.title': 'Share removed by its recipient',
  'notif.federation.released.body': '{peer} removed {name} from their e-drive.',
  'notif.federation.inactive.title': 'Share unused for 30 days',
  'notif.federation.inactive.body': '{peer} has not used {name} for {days} days. You can revoke it.',
  'notif.move.done.title': 'Move finished',
  'notif.move.done.body': '{files} files moved to another space.',
  'notif.move.failed.title': 'Move incomplete',
  'notif.move.failed.body': '{files} files moved, {failed} could not be moved and stay where they were.',

  // Instance alerts (Settings > System)
  'alert.tool.missing': '{tool} is not installed. This turns off: {feature}.',
  'alert.space.offline': 'Space "{space}" is offline: its folder cannot be reached.',
  'alert.space.suspended': 'Space "{space}" is suspended: many files disappeared and need your confirmation.',
  'alert.disk.full': 'The disk of space "{space}" is {percent}% full.',
  'alert.backup.failed': 'The last backup failed: {error}',
  'alert.backup.stale': { one: 'No backup has succeeded for {count} hour.', other: 'No backup has succeeded for {count} hours.' },
  'alert.backup.db': 'The last copy of the databases failed: {error}',
  'alert.update.reverted': 'The updated server binary failed to start several times: the version of the image runs instead.',
  'alert.update.image': 'Image update required: version {latest} needs image {image} or later (current {current}).',
  'alert.update.binary': 'Version {latest} is available (current {current}).',
  'alert.import.interrupted': 'An import was interrupted. Resume it from the Import tab.',
  'alert.import.failed': 'The last import failed: {error}',

  // Notes of an import report
  'importNote.metadata.indexLater': 'Some files could not be indexed right away: their metadata was not stored (a scan will index them).',
  'importNote.metadata.notStored': 'The metadata of some files could not be stored: {error}',
  'importNote.import.veryLarge': 'A very large import: duplicates between files of this import are only detected for the first files.',
  'importNote.album.notFilled': { one: '{count} file could not be added to the album "{album}".', other: '{count} files could not be added to the album "{album}".' },
  'importNote.albums.notFilled': 'The albums were not all filled: {error}',
  'importNote.album.notCreated': 'The album "{album}" was not created: {error}',
  'importNote.archives.kept': 'The archives were kept because some entries could not be imported.',
  'importNote.archive.notDeleted': 'The archive {archive} could not be deleted: {error}',

  // Reasons why entries are not imported
  'importSkip.skip.systemFiles': 'System files',
  'importSkip.skip.noDestination': 'No destination is selected for these files',
  'importSkip.skip.indexPages': 'Files at the top of the Takeout (index pages)',
  'importSkip.skip.photosOff': 'Google Photos is not selected',
  'importSkip.skip.photosTrash': 'In the Google Photos trash',
  'importSkip.skip.driveOff': 'Google Drive is not selected',
  'importSkip.skip.links': 'Links and special files',
  'importSkip.skip.product': '{product} is not imported',

  // API errors (the `code` of an error answer)
  'apiError.app_unavailable': 'This server has no Android app to download.',
  'apiError.name_taken': 'An item with that name already exists.',
  'apiError.space_online': 'This space is online. Only an offline space can be removed.',
  'apiError.read_only': 'The space is read-only: nothing can be changed in it.',
  'apiError.receiving_disabled': 'The To sort folder is not turned on.',
  'apiError.receiving_offline': 'The space of the To sort folder is offline. Try again when it is back.',
  'apiError.remote_gone': 'This share is no longer available.',
  'apiError.remote_unavailable': 'The other e-drive is not reachable. Try again later.',
  'apiError.link_unavailable': 'This link is not available or cannot be added to an e-drive.',
  'apiError.key_mismatch': 'The other e-drive presents a different identity key than the one pinned at first contact.',
  'apiError.version_conflict': 'This item changed in the meantime. Refresh the folder and try again.',
  'apiError.read_only_share': 'This share is read-only.',
  'apiError.invalid_name': 'That name is not valid.',
  'apiError.storage_full': 'The disk is full.',
  'apiError.invalid_json': 'The request was malformed.',
  'apiError.nothing_to_update': 'There is nothing to change.',
  'apiError.unauthenticated': 'Your session has expired. Sign in again.',
  'apiError.csrf': 'The request was refused by the server.',
  'apiError.rate_limited': 'Too many attempts. Try again later.',
  'apiError.invalid_credentials': 'The password or the code is not right.',
  'apiError.invalid_setup_token': 'The setup token is not valid or has expired.',
  'apiError.setup_not_found': 'This step has expired. Start again.',
  'apiError.invalid_code': 'The verification code is not right.',
  'apiError.reauth_required': 'Enter your password and one verification code.',
  'apiError.locked': 'This setting is set by an environment variable and cannot be changed here.',
  'apiError.internal': 'The server hit an unexpected error. Try again.',

  // Why a destination is suggested in the inbox ("To sort")
  'inboxReason.journal': { one: '{count} similar file was moved to {path}', other: '{count} similar files were moved to {path}' },
  'inboxReason.rule': 'Rule “{rule}”',
  'inboxReason.folderName': 'File name matches folder “{folder}”',

  // Why a copy of a group of duplicates is the one to keep
  'dupReason.album': 'In an album',
  'dupReason.favorite': 'Favourite',
  'dupReason.resolution': 'Highest resolution',
  'dupReason.metadata': 'Most complete metadata',
  'dupReason.oldest': 'Oldest',
  'dupReason.shortPath': 'Shortest path',
  'dupReason.first': 'First by path',

  // Why an import failed, or why an archive could not be read
  'importFailure.import.tooManyErrors': 'Too many consecutive errors: the destination may be unavailable.',
  'importFailure.import.notEnoughRoom': 'Not enough room in "{space}": {needed} are needed and {free} are free (simulate to see how much is new).',
  'importReason.archive.notRead': 'The archive was not read: {error}',
  'importReason.archive.stopped': 'The archive stopped being readable: {error}',

  // What the server says about a finished backup run
  'backupNote.canceled': 'Canceled',
  'backupNote.warnings': 'Warnings: {details}',
  'backupNote.skipped': 'Skipped: {details}',

  // The outcome of the test of a backup destination
  'backupTest.rsync.missing': 'rsync is not installed on this machine.',
  'backupTest.ssh.missing': 'ssh is not installed on this machine.',
  'backupTest.folder.ok': 'The folder can be written to.',
  'backupTest.folder.failed': 'This folder cannot be used: {error}',
  'backupTest.host.unreachable': 'The machine cannot be reached: {error}',
  'backupTest.host.unknown': 'Check that this fingerprint is the one of your machine, then accept it.',
  'backupTest.host.changed':
    'The key of this host is not the one you accepted before. Someone may be intercepting the connection, or the host was reinstalled: accept the new fingerprint only if you expect it.',
  'backupTest.ssh.ok': 'Connected. The folder can be written to.',
  'backupTest.ssh.failed': 'The machine answers but the backup cannot use it: {error}',
  'backupTest.remote.rsync.missing': 'rsync is not installed on the remote machine.',

  // Why a copy from another e-drive failed
  'copyError.copy.interrupted': 'Interrupted by a restart and could not be resumed: {error}',
  'copyError.copy.someFailed': { one: '{count} file could not be copied.', other: '{count} files could not be copied.' },
  'copyError.copy.remoteGone': 'This share is no longer available.',
  'copyError.copy.remoteUnavailable': 'The other e-drive is not reachable.',

  // Why a move to another space failed or partly failed
  'moveError.move.someFailed': { one: '{count} file could not be moved and stays where it was.', other: '{count} files could not be moved and stay where they were.' },
  'moveError.move.unavailable': 'The move stopped because a space is not available: {error}',
  'moveError.move.interrupted': 'Interrupted by a restart and could not be resumed: {error}',
  // Helper programs (what each one enables)
  'tool.vipsthumbnail.enables': 'Thumbnails of pictures',
  'tool.ffmpeg.enables': 'Posters of videos',
  'tool.pdftotext.enables': 'Search inside PDF files',
  'tool.rsync.enables': 'Backup to another disk or machine',
  'tool.ssh.enables': 'Backup to another machine over SSH',
} as const

const fr: { [K in keyof typeof en]: string | { other: string; one?: string } } = {
  'notif.auth.lockout.title': 'Connexion bloquée après des échecs répétés',
  'notif.auth.lockout.body': 'Trop de tentatives de connexion ont échoué (la dernière depuis {ip}). La connexion est suspendue pour un moment.',
  'notif.backup.rsync.failed.title': 'Échec de la sauvegarde',
  'notif.backup.db.failed.title': 'Échec de la copie des bases de données',
  'notif.backup.rsync.recovered.title': 'La sauvegarde fonctionne de nouveau',
  'notif.backup.rsync.recovered.body': 'La dernière exécution a réussi après un échec.',
  'notif.backup.db.recovered.title': 'La copie des bases de données fonctionne de nouveau',
  'notif.backup.db.recovered.body': 'La dernière exécution a réussi après un échec.',
  'notif.duplicates.found.title': 'Nouveaux doublons trouvés',
  'notif.duplicates.found.body': {
    one: '{count} nouveau groupe de fichiers en double ou similaires attend votre revue.',
    other: '{count} nouveaux groupes de fichiers en double ou similaires attendent votre revue.',
  },
  'notif.import.done.title': 'Import terminé',
  'notif.import.done.body': 'Fichiers importés : {imported}, doublons ignorés : {duplicates}, erreurs : {errors}.',
  'notif.import.failed.title': 'Échec de l’import',
  'notif.import.canceled.title': 'Import annulé',
  'notif.import.preview.done.title': 'Vérification de l’import terminée',
  'notif.import.preview.done.body': 'Fichiers qui seraient importés : {imported}, doublons ignorés : {duplicates}, erreurs : {errors}.',
  'notif.import.preview.failed.title': 'Échec de la vérification de l’import',
  'notif.import.preview.canceled.title': 'Vérification de l’import annulée',
  'notif.space.offline.title': 'L’espace « {space} » est hors ligne',
  'notif.space.online.title': 'L’espace « {space} » est de nouveau en ligne',
  'notif.update.available.title': 'Une nouvelle version est disponible',
  'notif.federation.claimed.title': 'Partage ajouté à un autre e-drive',
  'notif.federation.claimed.body': '{peer} a ajouté {name} à son e-drive.',
  'notif.federation.released.title': 'Partage retiré par son destinataire',
  'notif.federation.released.body': '{peer} a retiré {name} de son e-drive.',
  'notif.federation.inactive.title': 'Partage inutilisé depuis 30 jours',
  'notif.federation.inactive.body': '{peer} n’utilise plus {name} depuis {days} jours. Vous pouvez le révoquer.',
  'notif.move.done.title': 'Déplacement terminé',
  'notif.move.done.body': '{files} fichiers déplacés vers un autre espace.',
  'notif.move.failed.title': 'Déplacement incomplet',
  'notif.move.failed.body': '{files} fichiers déplacés, {failed} n’ont pas pu l’être et restent où ils étaient.',
  'notif.update.available.body': 'La version {latest} est disponible (actuelle : {current}).',

  'alert.tool.missing': '{tool} n’est pas installé. Cela désactive : {feature}.',
  'alert.space.offline': 'L’espace « {space} » est hors ligne : son dossier est inaccessible.',
  'alert.space.suspended': 'L’espace « {space} » est suspendu : de nombreux fichiers ont disparu et attendent votre confirmation.',
  'alert.disk.full': 'Le disque de l’espace « {space} » est plein à {percent} %.',
  'alert.backup.failed': 'La dernière sauvegarde a échoué : {error}',
  'alert.backup.stale': { one: 'Aucune sauvegarde n’a réussi depuis {count} heure.', other: 'Aucune sauvegarde n’a réussi depuis {count} heures.' },
  'alert.backup.db': 'La dernière copie des bases de données a échoué : {error}',
  'alert.update.reverted': 'Le binaire du serveur mis à jour n’a pas pu démarrer à plusieurs reprises : la version de l’image est utilisée à la place.',
  'alert.update.image': 'Mise à jour de l’image requise : la version {latest} demande l’image {image} ou une version plus récente (actuelle : {current}).',
  'alert.update.binary': 'La version {latest} est disponible (actuelle : {current}).',
  'alert.import.interrupted': 'Un import a été interrompu. Reprenez-le depuis l’onglet Importer.',
  'alert.import.failed': 'Le dernier import a échoué : {error}',

  'importNote.metadata.indexLater': 'Certains fichiers n’ont pas pu être indexés tout de suite : leurs métadonnées n’ont pas été enregistrées (une analyse les indexera).',
  'importNote.metadata.notStored': 'Les métadonnées de certains fichiers n’ont pas pu être enregistrées : {error}',
  'importNote.import.veryLarge': 'Import très volumineux : les doublons entre les fichiers de cet import ne sont détectés que pour les premiers fichiers.',
  'importNote.album.notFilled': { one: '{count} fichier n’a pas pu être ajouté à l’album « {album} ».', other: '{count} fichiers n’ont pas pu être ajoutés à l’album « {album} ».' },
  'importNote.albums.notFilled': 'Les albums n’ont pas tous été remplis : {error}',
  'importNote.album.notCreated': 'L’album « {album} » n’a pas été créé : {error}',
  'importNote.archives.kept': 'Les archives ont été conservées car certaines entrées n’ont pas pu être importées.',
  'importNote.archive.notDeleted': 'L’archive {archive} n’a pas pu être supprimée : {error}',

  'importSkip.skip.systemFiles': 'Fichiers système',
  'importSkip.skip.noDestination': 'Aucune destination n’est choisie pour ces fichiers',
  'importSkip.skip.indexPages': 'Fichiers à la racine du Takeout (pages d’index)',
  'importSkip.skip.photosOff': 'Google Photos n’est pas sélectionné',
  'importSkip.skip.photosTrash': 'Dans la corbeille de Google Photos',
  'importSkip.skip.driveOff': 'Google Drive n’est pas sélectionné',
  'importSkip.skip.links': 'Liens et fichiers spéciaux',
  'importSkip.skip.product': '{product} n’est pas importé',

  'apiError.app_unavailable': 'Ce serveur n’a pas d’application Android à télécharger.',
  'apiError.name_taken': 'Un élément portant ce nom existe déjà.',
  'apiError.space_online': 'Cet espace est en ligne. Seul un espace hors ligne peut être retiré.',
  'apiError.remote_gone': 'Ce partage n’est plus disponible.',
  'apiError.remote_unavailable': 'L’autre e-drive est injoignable. Réessayez plus tard.',
  'apiError.link_unavailable': 'Ce lien n’est pas disponible ou ne peut pas être ajouté à un e-drive.',
  'apiError.key_mismatch': 'L’autre e-drive présente une autre clé d’identité que celle retenue au premier contact.',
  'apiError.version_conflict': 'Cet élément a changé entre-temps. Actualisez le dossier et réessayez.',
  'apiError.read_only_share': 'Ce partage est en lecture seule.',
  'apiError.read_only': 'L’espace est en lecture seule : rien ne peut y être modifié.',
  'apiError.receiving_disabled': 'Le dossier À ranger n’est pas activé.',
  'apiError.receiving_offline': 'L’espace du dossier À ranger est hors ligne. Réessayez à son retour.',
  'apiError.invalid_name': 'Ce nom n’est pas valide.',
  'apiError.storage_full': 'Le disque est plein.',
  'apiError.invalid_json': 'La requête est mal formée.',
  'apiError.nothing_to_update': 'Il n’y a rien à modifier.',
  'apiError.unauthenticated': 'Votre session a expiré. Reconnectez-vous.',
  'apiError.csrf': 'La requête a été refusée par le serveur.',
  'apiError.rate_limited': 'Trop de tentatives. Réessayez plus tard.',
  'apiError.invalid_credentials': 'Le mot de passe ou le code n’est pas correct.',
  'apiError.invalid_setup_token': 'Le jeton de configuration n’est pas valide ou a expiré.',
  'apiError.setup_not_found': 'Cette étape a expiré. Recommencez.',
  'apiError.invalid_code': 'Le code de vérification n’est pas correct.',
  'apiError.reauth_required': 'Saisissez votre mot de passe et un code de vérification.',
  'apiError.locked': 'Ce réglage est défini par une variable d’environnement et ne peut pas être modifié ici.',
  'apiError.internal': 'Le serveur a rencontré une erreur inattendue. Réessayez.',

  'inboxReason.journal': { one: '{count} fichier similaire a été déplacé vers {path}', other: '{count} fichiers similaires ont été déplacés vers {path}' },
  'inboxReason.rule': 'Règle « {rule} »',
  'inboxReason.folderName': 'Le nom du fichier correspond au dossier « {folder} »',

  'dupReason.album': 'Dans un album',
  'dupReason.favorite': 'Favori',
  'dupReason.resolution': 'Résolution la plus haute',
  'dupReason.metadata': 'Métadonnées les plus complètes',
  'dupReason.oldest': 'Le plus ancien',
  'dupReason.shortPath': 'Chemin le plus court',
  'dupReason.first': 'Premier par chemin',

  'importFailure.import.tooManyErrors': 'Trop d’erreurs consécutives : la destination est peut-être indisponible.',
  'importFailure.import.notEnoughRoom': 'Pas assez de place dans « {space} » : {needed} nécessaires, {free} libres (lancez une simulation pour voir ce qui est nouveau).',
  'importReason.archive.notRead': 'L’archive n’a pas été lue : {error}',
  'importReason.archive.stopped': 'L’archive est devenue illisible : {error}',

  'backupNote.canceled': 'Annulée',
  'backupNote.warnings': 'Avertissements : {details}',
  'backupNote.skipped': 'Ignorés : {details}',

  'backupTest.rsync.missing': 'rsync n’est pas installé sur cette machine.',
  'backupTest.ssh.missing': 'ssh n’est pas installé sur cette machine.',
  'backupTest.folder.ok': 'Le dossier est accessible en écriture.',
  'backupTest.folder.failed': 'Ce dossier ne peut pas être utilisé : {error}',
  'backupTest.host.unreachable': 'La machine est injoignable : {error}',
  'backupTest.host.unknown': 'Vérifiez que cette empreinte est bien celle de votre machine, puis acceptez-la.',
  'backupTest.host.changed':
    'La clé de cette machine n’est pas celle que vous aviez acceptée. Quelqu’un intercepte peut-être la connexion, ou la machine a été réinstallée : n’acceptez la nouvelle empreinte que si vous vous y attendez.',
  'backupTest.ssh.ok': 'Connecté. Le dossier est accessible en écriture.',
  'backupTest.ssh.failed': 'La machine répond, mais la sauvegarde ne peut pas l’utiliser : {error}',
  'backupTest.remote.rsync.missing': 'rsync n’est pas installé sur la machine distante.',

  'copyError.copy.interrupted': 'Interrompue par un redémarrage et impossible à reprendre : {error}',
  'copyError.copy.someFailed': { one: '{count} fichier n’a pas pu être copié.', other: '{count} fichiers n’ont pas pu être copiés.' },
  'copyError.copy.remoteGone': 'Ce partage n’est plus disponible.',
  'copyError.copy.remoteUnavailable': 'L’autre e-drive est injoignable.',

  'moveError.move.someFailed': { one: '{count} fichier n’a pas pu être déplacé et reste où il était.', other: '{count} fichiers n’ont pas pu être déplacés et restent où ils étaient.' },
  'moveError.move.unavailable': 'Le déplacement s’est arrêté car un espace n’est pas disponible : {error}',
  'moveError.move.interrupted': 'Interrompu par un redémarrage et impossible à reprendre : {error}',
  'tool.vipsthumbnail.enables': 'Miniatures des images',
  'tool.ffmpeg.enables': 'Vignettes des vidéos',
  'tool.pdftotext.enables': 'Recherche dans les fichiers PDF',
  'tool.rsync.enables': 'Sauvegarde vers un autre disque ou une autre machine',
  'tool.ssh.enables': 'Sauvegarde vers une autre machine via SSH',
}

const t = defineMessages(en, fr)

/** Parameters of a message as the server sends them: only strings and numbers are kept. */
export function cleanParams(raw: unknown): Params {
  const out: Params = {}
  if (typeof raw === 'object' && raw !== null) {
    for (const [k, v] of Object.entries(raw)) if (typeof v === 'string' || typeof v === 'number') out[k] = v
  }
  return out
}

function placeholders(msg: string | Record<string, string | undefined>): string[] {
  const texts = typeof msg === 'string' ? [msg] : Object.values(msg)
  const names = new Set<string>()
  for (const text of texts) for (const m of (text ?? '').matchAll(/\{(\w+)\}/g)) names.add(m[1]!)
  return [...names]
}

/**
 * The text of a server message in the language of the interface: `key` (for example `notif.import.done.title`) when
 * the catalog has it and `params` hold all its placeholders, else `fallback` (the English text of the server).
 */
export function translateServer(key: string, params: unknown, fallback: string): string {
  if (!Object.prototype.hasOwnProperty.call(en, key)) return fallback
  const p = cleanParams(params)
  const msg = en[key as keyof typeof en] as string | Record<string, string | undefined>
  if (!placeholders(msg).every((name) => name in p)) return fallback
  return t(key as keyof typeof en, p)
}

/** True when the catalog has an entry for `key`. */
export function hasServerText(key: string): boolean {
  return Object.prototype.hasOwnProperty.call(en, key)
}

/** What a helper program enables, in the language of the interface (the server's English text for an unknown one). */
export function toolEnables(name: string, fallback: string): string {
  return translateServer(`tool.${name}.enables`, {}, fallback)
}
