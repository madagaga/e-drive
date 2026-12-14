import { vi } from 'vitest'

// A controllable IntersectionObserver for the tests (jsdom has none). `fire(true)` reports the observed element as
// visible on every live observer; `instances` lists the observers created and not disconnected.

export class MockIntersectionObserver {
  static instances: MockIntersectionObserver[] = []
  static created = 0
  elements: Element[] = []
  disconnected = false

  constructor(
    private readonly cb: IntersectionObserverCallback,
    readonly options?: IntersectionObserverInit,
  ) {
    MockIntersectionObserver.created++
    MockIntersectionObserver.instances.push(this)
  }

  observe(el: Element): void {
    this.elements.push(el)
  }
  unobserve(): void {}
  disconnect(): void {
    this.disconnected = true
    this.elements = []
  }
  takeRecords(): IntersectionObserverEntry[] {
    return []
  }
  report(isIntersecting: boolean): void {
    for (const target of this.elements) this.cb([{ isIntersecting, target } as IntersectionObserverEntry], this as unknown as IntersectionObserver)
  }
}

export function installIntersectionObserver(): void {
  MockIntersectionObserver.instances = []
  MockIntersectionObserver.created = 0
  vi.stubGlobal('IntersectionObserver', MockIntersectionObserver)
}

export function removeIntersectionObserver(): void {
  vi.stubGlobal('IntersectionObserver', undefined)
}

/** The live observers (not disconnected). */
export function liveObservers(): MockIntersectionObserver[] {
  return MockIntersectionObserver.instances.filter((o) => !o.disconnected)
}

/** Reports the sentinel(s) as visible (or not) to every live observer. */
export function fireIntersection(isIntersecting = true): void {
  for (const o of liveObservers()) o.report(isIntersecting)
}
