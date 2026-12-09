import { readonly, ref } from 'vue'

// Minimal home-grown routing: history.pushState + popstate, state shared at module level.

function currentPath(): string {
  const p = window.location.pathname.replace(/\/+$/, '')
  return p === '' ? '/' : p
}

const path = ref(currentPath())
/** Query string of the location ('' or '?a=b'), for the pages that take parameters. */
const search = ref(window.location.search)

function sync(): void {
  path.value = currentPath()
  search.value = window.location.search
}

window.addEventListener('popstate', sync)

export function navigate(to: string, opts: { replace?: boolean } = {}): void {
  if (to === window.location.pathname + window.location.search) return
  if (opts.replace) window.history.replaceState(null, '', to)
  else window.history.pushState(null, '', to)
  sync()
}

/** Click handler for <a href>: lets Ctrl/Cmd/Shift/middle-click through. */
export function onLinkClick(e: MouseEvent, to: string): void {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
  e.preventDefault()
  navigate(to)
}

export function useRoute() {
  return { path: readonly(path), search: readonly(search), navigate, onLinkClick }
}
