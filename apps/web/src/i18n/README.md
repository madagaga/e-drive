# i18n

A tiny home-made, reactive translation layer (no `vue-i18n`). **English is the source language and the fallback**;
French (`fr`) is the only other language so far.

## How it works

- `index.ts` holds the shared machinery: `locale`, `localePref`, `setLocalePref`, `defineMessages`, and the
  locale-aware formatters (`formatNumber`, `formatDateStyle`, `formatRelative`). Do not edit it unless the pattern
  itself must change.
- Each area of the app owns **one catalog file** `src/i18n/<area>.ts` (`shell.ts`, `auth.ts`, `settings.ts`,
  `photos.ts`, ...). Two agents never edit the same catalog. A catalog exports one function, `t`.
- `locale` comes from the saved choice (Settings > Account > Appearance, kept in `localStorage` under
  `e-drive.locale`), else from `navigator.languages` (anything starting with `fr` gives French), else English.
  `<html lang>` follows it. Changing the language applies immediately: `t` reads `locale`, so every template and
  `computed` that calls it re-renders.

## Writing a catalog

```ts
import { defineMessages } from '.'

export const t = defineMessages(
  {
    'trash.title': 'Trash',
    'trash.deleted': 'Deleted {when}',
    'trash.count': { one: '{count} item', other: '{count} items' },
  },
  {
    'trash.title': 'Corbeille',
    'trash.deleted': 'Supprimé {when}',
    'trash.count': { one: '{count} élément', other: '{count} éléments' },
  },
)
```

- The first object is English, the second French. The French object must have **exactly the same keys**: a missing
  or extra key is a TypeScript error (`bun run typecheck`). `t('unknown.key')` is an error too.
- Use it in a template: `{{ t('trash.title') }}`, `:aria-label="t('trash.title')"`, or in a script **inside a function
  or `computed`** (never in a module-level constant: it would be frozen in the language of the first render).
- Keys are `group.name` in lowerCamelCase: the group is the component or feature (`trash.`, `lightbox.`),
  the name says what the text is (`title`, `empty`, `confirmDelete`). Keep one flat object per language.
- If a catalog names `t` the same as something local (a `v-for="t in ..."` loop variable, a parameter), rename the
  local one. To use two catalogs in one file: `import { t as ts } from '../i18n/shell'`.

## Params and plurals

- `{name}` placeholders: `t('trash.deleted', { when: formatDateTime(iso) })`. Values are inserted as they are:
  format numbers, sizes and dates **before** (`formatSize`, `formatDate`, `formatNumber`).
- Plurals: write `{ one: '...', other: '...' }` (other categories `zero`, `two`, `few`, `many` are allowed; `other`
  is required) and pass `count`: `t('trash.count', { count: n })`. The variant is chosen by `Intl.PluralRules` of the
  active language (French: 0 and 1 are `one`). A message that has `{count}` in text but no variants is a plain string.
- **Never concatenate translated fragments** (`t('a') + ' ' + t('b')`) and never build a sentence from parts:
  word order and grammar differ. One sentence = one key, with placeholders for the variable parts. A fixed
  separator like ` · ` between two independent messages is fine.
- Text with markup (a link or `<strong>` inside a sentence): split into independent sentences, or keep the markup
  out of the sentence. Do not put HTML in messages.

## Formatting

Use these instead of ad-hoc `toFixed`, `toLocaleString` or module-level `Intl.*` formatters (those are frozen to the
language of the first render):

- `formatSize(bytes)` (`lib/format.ts`): `1.2 MB` in English, `1,2 Mo` in French (units o, Ko, Mo, Go, To).
- `formatDate(iso)`, `formatDateTime(iso)` (`lib/format.ts`), `formatDateStyle(date, options)`,
  `formatNumber(n, options?)`, `formatRelative(value, unit)` (`i18n/index.ts`).
- `relativeTime(iso)` ("5 min ago") in `lib/notifications.ts` is already translated.

## Style

- English stays the source: write the English text first, keep it as it is today. Do not rewrite English wording.
- French: address the user with **"vous"**, short and plain, no jargon, same register as the English.
  Keep product words as they are used in the shell: space = "espace", trash = "corbeille", inbox = "À ranger",
  favourites = "favoris", sign in = "se connecter", settings = "paramètres".
- French typography: a **no-break space** (` `) before `:` `;` `!` `?` and inside `« »` (`« texte »`);
  use the ellipsis character `…` and the typographic apostrophe `’` (a plain `'` is acceptable but be consistent
  within a file). Units keep a no-break space (`12 Mo`).
- Write ` ` as the escape in source, not as a literal invisible character.
- Texts that come from the server carry a stable `code` and `params` beside their English text (notifications, instance alerts, notes of an import report, API errors). They are translated in `server.ts` (`notif.<code>.title|body`, `alert.<code>`, `importNote.<code>`, `importSkip.<code>`, `apiError.<code>`) through `translateServer(key, params, fallback)`, which returns the English text of the server when the key or a parameter is missing. A server code needs an entry in both languages; a code without one still works (English). Raw technical details (`{error}` of a failed run) stay as the server wrote them.
- User data (file names, space names) is never translated.

## Tests

Existing tests run in English (the default in jsdom). To test French: `setLocalePref('fr')` and reset it in
`afterEach` (see `i18n.test.ts`).
