# Accessibility

Target: **WCAG 2.2 level AA** for the web app (`apps/web`). This page records what was checked, what is enforced by
automated tests, the known gaps, and how to test by hand.

## What was checked

A static review of every view and component, then an automated check.

| Area | Result |
| --- | --- |
| Landmarks | Skip link to `#main`; one `<main>`; `<nav>` with a label for the sidebar, settings, breadcrumbs; `role="search"` on the search form. The settings page used to nest a second `<main>`: fixed. |
| Headings | One `<h1>` per page, no skipped levels. Settings tabs and the home page had no `<h1>`: fixed (the tab title is now the `<h1>`, cards are `<h2>`). The import report used `<h4>` under an `<h2>`: now `<h3>`. |
| Controls | Everything clickable is a `<button>` or `<a>`. The photo tile was a `role="button"` containing a real button (nested interactive, unusable with a screen reader): the cell is now a button and the check mark its sibling. |
| Names | Every icon-only button has an `aria-label`. The sidebar badges used `aria-label` on a `<span>` (ignored by most screen readers): they now use visible text plus visually hidden text. |
| Forms | All fields have a `<label>` (or `aria-label`). Fields in an error state now carry `aria-invalid` and, when an error message exists, `aria-describedby` (login recovery code, name dialog, password, display name, setup, 6-digit code boxes, settings parameters). |
| Live regions | Toasts (`role="status"`), errors (`role="alert"`), upload progress (`<progress>` with a name), import progress, loading spinners (`role="status"`). The lightbox now announces the new picture and its position when the arrow keys move through the strip. |
| Dialogs and menus | `AppDialog` uses native `<dialog>` + `showModal()` (focus trap, Escape, inert background, labelled by its title). Context menus: arrow keys, Home/End, Escape, focus restore, Tab closes. Notification panel: Escape, arrows, focus restore. Lightbox: `aria-modal`, own focus trap, Escape, focus restore. The mobile navigation drawer now moves the focus in, closes on Escape and gives the focus back to the menu button. |
| Photo grid | Each tile is one tab stop (Enter opens, Space selects); the drive list is a `listbox` with `aria-activedescendant`, arrow keys, Enter, F2, Delete. |
| Focus | Global `:focus-visible` outline (accent, 2px). Custom controls that hide the native outline provide their own ring (menus, notification panel, code boxes, search box, theme cards). The photo tile ring is a double ring so that it shows on any picture. Toast buttons use a ring that follows the toast colour. |
| Motion | `prefers-reduced-motion` zeroes transitions and animations globally (`tokens.css`). |
| Timing | Toasts pause while the pointer or the keyboard is on them and restart afterwards; toasts with an action stay 10 s (errors 8 s, others 5 s). |
| Images | Thumbnails are decorative (`alt=""`: the tile or row already carries the file name); the lightbox picture uses the file name as `alt`; icons are `aria-hidden`. |
| Tables | The two data tables (inbox, activity log) use `<th scope="col">`. |
| Language | `<html lang>` follows the interface language (see `src/i18n/README.md`). |

### Contrast

Text tokens were computed in both themes by `src/a11y/tokens.test.ts` (WCAG relative luminance). Every text token passes
4.5:1 on every surface it is used on, and focus rings, input borders and status colours pass 3:1. Tokens that failed:

| Token | Theme | Before | After |
| --- | --- | --- | --- |
| button label on `--color-danger` (new `--color-danger-contrast`) | dark | `#ffffff`, 3.01:1 | `#1c1d1f`, 5.61:1 (light stays `#ffffff`, 6.47:1) |
| badge label on `--color-warn` (new `--color-warn-contrast`) | dark | `#ffffff`, 2.68:1 | `#1c1d1f`, 6.30:1 (light stays `#ffffff`, 5.02:1) |
| `--color-accent-hover` (white label on the hovered primary button) | dark | `#138a81`, 4.22:1 | `#128278`, 4.68:1 |
| input and code-box borders (new `--color-border-input`, WCAG 1.4.11) | light | `--color-border-strong` `#d6d6d0`, 1.46:1 | `#949490`, 3.04:1 |
| same | dark | `--color-border-strong` `#484c4a`, 1.94:1 | `#6b706d`, 3.36:1 |

`--color-border-strong` itself is unchanged and is still used for decoration (file icon outlines).

## Automated checks

`bun run test` in `apps/web` runs:

- `src/a11y/tokens.test.ts`: contrast ratios computed from `src/styles/tokens.css` for the light, forced-dark and
  system-dark blocks (jsdom cannot compute contrast, so this is where it is covered).
- `src/a11y/a11y.test.ts`: [axe-core](https://github.com/dequelabs/axe-core) (dev dependency, called directly through
  `src/a11y/axe.ts`) with the WCAG 2.0/2.1/2.2 A and AA rules plus the best-practice rules, on: the app shell (landmarks,
  skip link, sidebar, header menus), the login page, a confirm dialog, a name dialog in its error state, the open
  notification panel, the import wizard (overview and first step), a settings tab (with the settings navigation), a
  photo tile, the toast host and the open lightbox. A harness test checks that axe really reports a missing button name
  or image alt. Colour contrast and the `region` rule are off in component tests (no layout in jsdom; fragments have no
  page landmarks), except the `region` rule on the full shell.

When adding a screen, add it to `a11y.test.ts`; when adding a colour pair, add it to `pairs` in `tokens.test.ts`.

## Known limitations

- Automated checks cover about a third of WCAG: keyboard flow, reading order and screen reader wording still need the
  manual walkthrough below.
- Contrast of text drawn over photos (video duration badge, selection check) relies on a dark scrim or a white ring, not
  on a computed ratio.
- The file-type tag of `FileIcon` (white on a per-type colour, 7 to 12 px) is decorative and hidden from assistive
  technology (the file name is next to it), so it is not held to 4.5:1.
- The drive grid is a single `listbox`: assistive technologies announce options, not a grid of cards; the "Folders" and
  "Files" group titles inside it are presentational.
- The lightbox zoom has keys (`+`, `-`, `0`) but panning a zoomed picture is pointer only.
- Drag and drop (reordering albums, dropping files to upload) has a keyboard alternative (the "New" menu, "Add to
  album") but not the drag itself.
- The 6-digit code field is six inputs; a screen reader announces "Digit 1" to "Digit 6" inside a labelled group. Paste
  fills all of them.
- Server-rendered public link pages (`/p/`) are Go templates and are not covered by these tests.
- Text sent by the server (notification bodies, API errors) is not translated and may be in English in the French UI.

## Testing by hand

### Keyboard only

Unplug the mouse and go through the app:

1. Load the page, press **Tab** once: the *Skip to content* link must appear; Enter moves the focus into the page.
2. Walk the whole shell with Tab and Shift+Tab: the focus ring is always visible, the order follows the visual order,
   nothing is skipped and there is no keyboard trap.
3. Open every menu (theme, account, "New", sort, context menu with Shift+F10 or the menu key): arrows, Home, End move,
   Enter selects, Escape closes and the focus returns to the button that opened it.
4. Open a dialog: the focus lands inside, Tab stays inside, Escape closes, the focus returns to the opener.
5. Drive: Tab into the list, arrows move, Shift+arrows extend, Space toggles, Enter opens, F2 renames, Delete trashes.
6. Photos: Tab between tiles, Enter opens the viewer, Space selects; in the viewer the arrows change picture, `i` shows
   the information, Escape closes and the focus returns to the tile.
7. Forms: submit with an empty or wrong value and check that the message is reachable (it is announced and the field is
   marked invalid).
8. At 400 % zoom (or a 320 px wide window) nothing is cut off and the navigation drawer works.

### Screen readers

- **NVDA** (Windows, with Firefox or Chrome): Insert+F7 lists landmarks, headings and links; H and D jump between
  headings and landmarks; Insert+Space toggles browse and focus mode (menus, listboxes and the code field use focus
  mode). Check that the toasts, the upload panel and the new picture in the viewer are read without moving the focus.
- **VoiceOver** (macOS Safari): Control+Option+U opens the rotor (landmarks, headings, links, form controls);
  Control+Option+Command+H jumps to the next heading. On iOS, swipe through the page and use the rotor the same way.
- Switch the language in Settings > Appearance and check that names and announcements follow it.

### Other

- Switch the theme to light and dark (and the OS setting "system") and look for unreadable text.
- Turn on "Reduce motion" in the OS: transitions and spinners must stop animating.
- Optional browser tools: the Chrome DevTools accessibility tree and Lighthouse; they complement, not replace, the steps
  above.
