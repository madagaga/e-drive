// Pure helpers of the Updates section of the settings.

/** Parses "1.2.3" or "v1.2.3"; null for anything else (a local build is "dev"). */
export function parseSemver(v: string): [number, number, number] | null {
  const m = /^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})$/.exec(v.trim())
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null
}

/** Negative, zero or positive like a comparator; null when either side is not a plain X.Y.Z version. */
export function compareSemver(a: string, b: string): number | null {
  const x = parseSemver(a)
  const y = parseSemver(b)
  if (!x || !y) return null
  for (let i = 0; i < 3; i++) {
    const d = (x[i] as number) - (y[i] as number)
    if (d !== 0) return d
  }
  return 0
}

/** What to tell the owner when an available binary update is refused (reasons of the server). */
export function describeBlockReason(reason: string): string {
  switch (reason) {
    case 'image update required':
      return 'Image update required: run docker compose pull, then docker compose up -d.'
    case 'not running from the e-drive image':
      return 'The binary can only be updated when e-drive runs from its image.'
    case 'unsupported platform':
      return 'No binary is published for this platform.'
    case 'state directory is not writable':
      return 'The state directory is not writable, so the binary cannot be replaced.'
    case 'image version unknown':
      return 'This image has no release version, so compatibility cannot be checked.'
    case 'development build':
      return 'This is a development build.'
    default:
      return reason
  }
}

export interface WaitOptions {
  /** Reads the version the server reports; rejects while it is down. */
  readVersion: () => Promise<string>
  sleep?: (ms: number) => Promise<void>
  intervalMs?: number
  timeoutMs?: number
  now?: () => number
}

/** Polls until the server reports `expected` (it goes down and comes back). False on timeout. */
export async function waitForVersion(expected: string, opts: WaitOptions): Promise<boolean> {
  const sleep = opts.sleep ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)))
  const now = opts.now ?? Date.now
  const interval = opts.intervalMs ?? 2000
  const deadline = now() + (opts.timeoutMs ?? 180_000)
  for (;;) {
    try {
      if ((await opts.readVersion()) === expected) return true
    } catch {
      // The server is restarting: keep polling.
    }
    if (now() >= deadline) return false
    await sleep(interval)
  }
}
