import { defineMessages } from '.'

// Short device descriptions built from a User-Agent (sessions, activity log).
export const t = defineMessages(
  {
    'ua.unknown': 'Unknown device',
    'ua.app': 'e-drive app',
    'ua.appOn': 'e-drive app on {system}',
    'ua.browserOn': '{browser} on {system}',
    'ua.someBrowserOn': 'Browser on {system}',
  },
  {
    'ua.unknown': 'Appareil inconnu',
    'ua.app': 'Application e-drive',
    'ua.appOn': 'Application e-drive sur {system}',
    'ua.browserOn': '{browser} sur {system}',
    'ua.someBrowserOn': 'Navigateur sur {system}',
  },
)
