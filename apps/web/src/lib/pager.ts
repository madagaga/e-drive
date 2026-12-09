// Cursor paging of a list that is shown while it loads (the photo timeline). Pure logic, no Vue:
// the owner is told through onChange when `items` has a new value.

export interface PageParams {
  cursor?: string
  /** Only for the first page after reset(before). */
  before?: string
}

export interface PageResult<T> {
  items: T[]
  next_cursor: string | null
}

export class Pager<T> {
  /** Everything loaded so far, in order. A new array after every page. */
  items: T[] = []
  /** True once the last page has been loaded. */
  done = false
  loading = false
  error: unknown = null

  private cursor: string | undefined
  private before: string | undefined
  private generation = 0
  private ctrl: AbortController | null = null
  private pending: Promise<void> | null = null
  private seen = new Set<string>()
  // True until the first page of the current list arrives: it then replaces the items of the previous list.
  private fresh = true

  constructor(
    private readonly fetchPage: (p: PageParams, signal: AbortSignal) => Promise<PageResult<T>>,
    private readonly keyOf: (t: T) => string,
    private readonly onChange: () => void = () => {},
  ) {}

  /**
   * Forgets what was loaded and starts again, optionally from a date (`before`). The old items stay in `items`
   * until the first page of the new list arrives, so the screen does not flash empty.
   */
  reset(before?: string): void {
    this.ctrl?.abort()
    this.ctrl = null
    this.generation++
    this.cursor = undefined
    this.before = before
    this.done = false
    this.loading = false
    this.error = null
    this.pending = null
    this.fresh = true
  }

  /** Edits the loaded items in place (an item was changed or removed by the user); `fn` returns the new list. */
  update(fn: (items: readonly T[]) => T[]): void {
    this.items = fn(this.items)
    this.onChange()
  }

  /** Loads the next page; does nothing while a page is loading or after the last one. Never rejects: see `error`. */
  loadNext(): Promise<void> {
    if (this.pending) return this.pending
    if (this.done) return Promise.resolve()
    const gen = this.generation
    const ctrl = new AbortController()
    this.ctrl = ctrl
    this.loading = true
    this.error = null
    const params: PageParams = {}
    if (this.cursor) params.cursor = this.cursor
    else if (this.before) params.before = this.before
    const run = this.fetchPage(params, ctrl.signal).then(
      (res) => {
        if (gen !== this.generation) return // reset meanwhile: the answer belongs to a list that is gone
        if (this.fresh) {
          this.items = []
          this.seen = new Set()
          this.fresh = false
        }
        const add: T[] = []
        for (const it of res.items) {
          const k = this.keyOf(it)
          if (this.seen.has(k)) continue
          this.seen.add(k)
          add.push(it)
        }
        this.items = this.items.length === 0 ? add : this.items.concat(add)
        this.cursor = res.next_cursor ?? undefined
        this.done = res.next_cursor === null
        this.loading = false
        this.pending = null
        this.onChange()
      },
      (e: unknown) => {
        if (gen !== this.generation) return
        this.error = e
        this.loading = false
        this.pending = null
        this.onChange()
      },
    )
    this.pending = run
    return run
  }
}
