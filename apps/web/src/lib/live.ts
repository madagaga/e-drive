// Pure helpers for Live Photos, video codecs and the "similar photos" strip of the lightbox.
import { t } from '../i18n/photos'

/** How long a finger must stay down on a Live Photo before its video plays. */
export const LONG_PRESS_MS = 450
/** A finger that moves farther than this (pixels) is panning or swiping, not pressing. */
export const LONG_PRESS_SLOP = 10

/** The node id of the video of a Live Photo, null for anything else. */
export function liveVideoOf(it: { kind: string; live_video?: string | null }): string | null {
  return it.kind === 'image' && it.live_video ? it.live_video : null
}

export interface LongPress {
  /** The pointer went down at (x, y). */
  down(x: number, y: number): void
  /** The pointer moved; a move beyond the slop cancels a press that has not fired yet. */
  move(x: number, y: number): void
  /** The pointer went up or was cancelled: stops what the press started. */
  up(): void
  /** True once the press has fired and not been released. */
  readonly active: boolean
}

/** A press-and-hold detector: `start` runs after `delay` ms of holding, `stop` when it is released afterwards. */
export function createLongPress(start: () => void, stop: () => void, delay = LONG_PRESS_MS, slop = LONG_PRESS_SLOP): LongPress {
  let timer: ReturnType<typeof setTimeout> | null = null
  let active = false
  let x0 = 0
  let y0 = 0
  const clear = (): void => {
    if (timer !== null) clearTimeout(timer)
    timer = null
  }
  return {
    down(x, y) {
      clear()
      x0 = x
      y0 = y
      timer = setTimeout(() => {
        timer = null
        active = true
        start()
      }, delay)
    },
    move(x, y) {
      if (timer !== null && Math.hypot(x - x0, y - y0) > slop) clear()
    },
    up() {
      clear()
      if (active) {
        active = false
        stop()
      }
    },
    get active() {
      return active
    },
  }
}

// Codec strings that browsers want in full when the bare four-character code is not recognised.
const FULL_CODEC: Record<string, string> = {
  avc1: 'avc1.42E01E',
  hvc1: 'hvc1.1.6.L93.B0',
  hev1: 'hev1.1.6.L93.B0',
  av01: 'av01.0.05M.08',
  vp09: 'vp09.00.10.08',
  vp08: 'vp8',
}

/**
 * Whether the browser can play a video, decided up front from its MIME type and the codec the server read in the
 * file (`canPlayType` is video.canPlayType). Unknown codec: true, the video is simply tried. QuickTime files are
 * tested as MP4: browsers play the same streams but do not list the QuickTime type.
 */
export function canPlayCodec(mime: string, codec: string | null | undefined, canPlayType: (type: string) => string): boolean {
  if (!codec) return true
  const type = mime === 'video/quicktime' ? 'video/mp4' : mime
  const tries = [codec]
  const full = FULL_CODEC[codec]
  if (full) tries.push(full)
  return tries.some((c) => canPlayType(`${type}; codecs="${c}"`) !== '')
}

/** "Similar photos (3)", or just the title while they are being looked for. */
export function similarTitle(count: number | null): string {
  return count === null ? t('similar.title') : t('similar.titleCount', { count })
}

/** A few words for the Hamming distance of two perceptual hashes. */
export function similarityLabel(distance: number): string {
  if (distance === 0) return t('similar.identical')
  if (distance <= 3) return t('similar.nearly')
  return t('similar.similar')
}
