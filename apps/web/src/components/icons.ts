// Inline SVG icon set (24x24 grid, stroke style from the design mockups).
// Each icon is a list of path "d" strings, rendered by Icon.vue: no external assets.

const circle = (cx: number, cy: number, r: number): string =>
  `M${cx - r} ${cy}a${r} ${r} 0 1 0 ${2 * r} 0 ${r} ${r} 0 1 0 ${-2 * r} 0`

const square = (x: number, y: number, s: number, r: number): string =>
  `M${x + r} ${y}h${s - 2 * r}a${r} ${r} 0 0 1 ${r} ${r}v${s - 2 * r}a${r} ${r} 0 0 1 ${-r} ${r}h${-(s - 2 * r)}a${r} ${r} 0 0 1 ${-r} ${-r}v${-(s - 2 * r)}a${r} ${r} 0 0 1 ${r} ${-r}z`

const FOLDER = 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z'
const LOCK_BODY = 'M7 11h10a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2z'
const EYE = 'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z'

export const icons = {
  logo: ['M4 9.5l8-4.5 8 4.5-8 4.5z', 'M4 14.5l8 4.5 8-4.5'],
  plus: ['M12 5v14M5 12h14'],
  upload: ['M12 16V4M7 9l5-5 5 5M5 20h14'],
  download: ['M12 4v11M7 10l5 5 5-5M5 20h14'],
  folder: [FOLDER],
  folderPlus: [FOLDER, 'M12 11v5M9.5 13.5h5'],
  folderMove: [FOLDER, 'M10 13h6M13.5 10.5L16 13l-2.5 2.5'],
  drive: ['M7 13h10a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z', 'M5 13l2.5-8h9L19 13', 'M16.5 16.5h.01'],
  photos: ['M6 4h12a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V7a3 3 0 0 1 3-3z', circle(9, 10, 2), 'M21 16l-5-5-9 9'],
  inbox: ['M3 13l3-8h12l3 8v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z', 'M3 13h5l1 2h6l1-2h5'],
  trash: ['M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13'],
  restore: ['M3 12a9 9 0 1 0 3-6.7M3 4v5h5'],
  refresh: ['M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5'],
  grid: [square(4, 4, 7, 1.5), square(13, 4, 7, 1.5), square(4, 13, 7, 1.5), square(13, 13, 7, 1.5)],
  list: ['M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01'],
  chevronLeft: ['M15 6l-6 6 6 6'],
  chevronRight: ['M9 6l6 6-6 6'],
  chevronDown: ['M6 9l6 6 6-6'],
  chevronUp: ['M6 15l6-6 6 6'],
  arrowUp: ['M12 19V5M6 11l6-6 6 6'],
  arrowDown: ['M12 5v14M18 13l-6 6-6-6'],
  arrowLeft: ['M19 12H5M11 6l-6 6 6 6'],
  check: ['M5 12.5l4.5 4.5L19 7.5'],
  x: ['M6 6l12 12M18 6L6 18'],
  lock: [LOCK_BODY, 'M8 11V8a4 4 0 0 1 8 0v3'],
  alert: [circle(12, 12, 9), 'M12 7.5v5.5M12 16.5h.01'],
  warning: ['M12 4l9.5 16h-19z', 'M12 10v4.5M12 17.2h.01'],
  bell: ['M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15z', 'M10 21h4'],
  clock: [circle(12, 12, 9), 'M12 7v5l3 2'],
  eye: [EYE, circle(12, 12, 3)],
  eyeOff: [EYE, circle(12, 12, 3), 'M4 4l16 16'],
  sun: [circle(12, 12, 4), 'M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4'],
  moon: ['M21 13.5A8.5 8.5 0 1 1 10.5 3a7 7 0 0 0 10.5 10.5z'],
  monitor: ['M4 5h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z', 'M8 21h8M12 17v4'],
  settings: [circle(12, 12, 3), 'M12 3v2.5M12 18.5V21M3 12h2.5M18.5 12H21M5.6 5.6l1.8 1.8M16.6 16.6l1.8 1.8M5.6 18.4l1.8-1.8M16.6 7.4l1.8-1.8'],
  logout: ['M9 4H5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h4M16 8l4 4-4 4M20 12H9'],
  menu: ['M4 6h16M4 12h16M4 18h16'],
  pencil: ['M4 20h4L19 9l-4-4L4 16z', 'M13.5 6.5l4 4'],
  pause: ['M8 5v14M16 5v14'],
  play: ['M7 5l12 7-12 7z'],
  copy: ['M8 8h11a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2z', 'M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3'],
  external: ['M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5'],
  more: ['M5 12h.01M12 12h.01M19 12h.01'],
  search: [circle(11, 11, 7), 'M16.5 16.5L21 21'],
  star: ['M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.8-5.2 2.8 1-5.8-4.3-4.1 5.9-.9z'],
  info: [circle(12, 12, 9), 'M12 11v5M12 8h.01'],
  archive: ['M3 5h18v4H3z', 'M5 9v9a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V9', 'M10 13h4'],
  hide: [EYE, 'M4 4l16 16'],
  rotateLeft: ['M4 12a8 8 0 1 0 2.3-5.7M4 4v5h5'],
  rotateRight: ['M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5'],
  albumAdd: [square(3, 5, 14, 2.5), 'M21 9v10a2 2 0 0 1-2 2H9', 'M10 9v6M7 12h6'],
  album: [square(3, 5, 14, 2.5), 'M21 9v10a2 2 0 0 1-2 2H9'],
  calendar: [square(4, 5, 16, 2), 'M4 10h16M9 3v4M15 3v4'],
  camera: ['M4 8a2 2 0 0 1 2-2h2l1.5-2h5L16 6h2a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z', circle(12, 13, 3.5)],
  link: ['M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1', 'M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1'],
  sort: ['M7 4v16M3 16l4 4 4-4M17 20V4M13 8l4-4 4 4'],
  user: [circle(12, 8, 4), 'M4 20a8 8 0 0 1 16 0'],
  shield: ['M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z', 'M9 12l2 2 4-4'],
  smartphone: ['M9 3h6a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z', 'M11 18h2'],
  sliders: ['M4 7h10M18 7h2M4 17h2M10 17h10', circle(16, 7, 2), circle(8, 17, 2)],
  server: ['M5 4h14a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z', 'M5 13h14a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-5a1 1 0 0 1 1-1z', 'M8 7.5h.01M8 16.5h.01'],
} as const satisfies Record<string, readonly string[]>

export type IconName = keyof typeof icons
