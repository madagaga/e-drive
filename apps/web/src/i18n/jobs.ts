import { defineMessages } from '.'

// Messages of the activity panel and of the notifications of the background jobs (composables/useJobs.ts, lib/jobs.ts).
export const t = defineMessages(
  {
    'jobs.title': 'Activity',
    'jobs.running': { one: '{count} task running', other: '{count} tasks running' },
    'jobs.failedCount': { one: '{count} task failed', other: '{count} tasks failed' },
    'jobs.clear': 'Clear finished',
    'jobs.expand': 'Expand activity',
    'jobs.collapse': 'Collapse activity',
    'jobs.cancel': 'Cancel {name}',
    'jobs.progressOf': 'Progress of {name}',

    // Names of the kinds of job
    'jobs.kind.duplicates.apply': 'Apply duplicate suggestions',
    'jobs.kind.trash.restore': 'Restore from the trash',
    'jobs.kind.trash.purge': 'Delete from the trash',
    'jobs.kind.trash.empty': 'Empty the trash',
    'jobs.kind.inbox.sort': 'Accept suggestions',

    // Status line
    'jobs.waiting': 'Waiting',
    'jobs.starting': 'Starting',
    'jobs.progress': '{done} of {total}',
    'jobs.progressBytes': '{done} of {total} · {bytesDone} of {bytesTotal}',
    'jobs.progressUnknown': { one: '{count} item done', other: '{count} items done' },
    'jobs.canceled': 'Canceled',
    'jobs.interrupted': 'Interrupted by a restart',
    'jobs.failed': 'Failed',
    'jobs.failedWith': 'Failed: {error}',
    'jobs.withFailures': '{summary}, {failed} failed',

    // Summaries of a finished job
    'jobs.done.duplicates.apply': { one: '{count} copy moved to the trash', other: '{count} copies moved to the trash' },
    'jobs.done.trash.restore': { one: '{count} item restored', other: '{count} items restored' },
    'jobs.done.trash.purge': { one: '{count} item deleted', other: '{count} items deleted' },
    'jobs.done.trash.empty': { one: '{count} item deleted', other: '{count} items deleted' },
    'jobs.done.inbox.sort': { one: '{count} item sorted', other: '{count} items sorted' },
    'jobs.done.other': { one: '{count} item processed', other: '{count} items processed' },

    // Toasts
    'jobs.toast.canceled': '{name} canceled. {summary}',
    'jobs.toast.interrupted': '{name} was interrupted by a restart. {summary}',
    'jobs.toast.failed': '{name} failed: {error}',
    'jobs.toast.undo': 'Undo',
    'jobs.toast.undoFailed': 'Could not start the undo: {error}',
  },
  {
    'jobs.title': 'Activité',
    'jobs.running': { one: '{count} tâche en cours', other: '{count} tâches en cours' },
    'jobs.failedCount': { one: '{count} tâche a échoué', other: '{count} tâches ont échoué' },
    'jobs.clear': 'Effacer les tâches terminées',
    'jobs.expand': 'Déplier l’activité',
    'jobs.collapse': 'Replier l’activité',
    'jobs.cancel': 'Annuler {name}',
    'jobs.progressOf': 'Progression de {name}',

    'jobs.kind.duplicates.apply': 'Appliquer les suggestions de doublons',
    'jobs.kind.trash.restore': 'Restaurer depuis la corbeille',
    'jobs.kind.trash.purge': 'Supprimer de la corbeille',
    'jobs.kind.trash.empty': 'Vider la corbeille',
    'jobs.kind.inbox.sort': 'Accepter les suggestions',

    'jobs.waiting': 'En attente',
    'jobs.starting': 'Démarrage',
    'jobs.progress': '{done} sur {total}',
    'jobs.progressBytes': '{done} sur {total} · {bytesDone} sur {bytesTotal}',
    'jobs.progressUnknown': { one: '{count} élément traité', other: '{count} éléments traités' },
    'jobs.canceled': 'Annulé',
    'jobs.interrupted': 'Interrompu par un redémarrage',
    'jobs.failed': 'Échec',
    'jobs.failedWith': 'Échec : {error}',
    'jobs.withFailures': '{summary}, {failed} en échec',

    'jobs.done.duplicates.apply': { one: '{count} copie déplacée dans la corbeille', other: '{count} copies déplacées dans la corbeille' },
    'jobs.done.trash.restore': { one: '{count} élément restauré', other: '{count} éléments restaurés' },
    'jobs.done.trash.purge': { one: '{count} élément supprimé', other: '{count} éléments supprimés' },
    'jobs.done.trash.empty': { one: '{count} élément supprimé', other: '{count} éléments supprimés' },
    'jobs.done.inbox.sort': { one: '{count} élément rangé', other: '{count} éléments rangés' },
    'jobs.done.other': { one: '{count} élément traité', other: '{count} éléments traités' },

    'jobs.toast.canceled': '{name} annulé. {summary}',
    'jobs.toast.interrupted': '{name} a été interrompu par un redémarrage. {summary}',
    'jobs.toast.failed': '{name} a échoué : {error}',
    'jobs.toast.undo': 'Annuler',
    'jobs.toast.undoFailed': 'Impossible de lancer l’annulation : {error}',
  },
)
