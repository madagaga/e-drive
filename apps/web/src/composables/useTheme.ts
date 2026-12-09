import { ref, watch } from 'vue'

export type ThemeMode = 'system' | 'light' | 'dark'

const KEY = 'e-drive.theme'

function load(): ThemeMode {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'light' || v === 'dark') return v
  } catch {
    // storage unavailable: system mode
  }
  return 'system'
}

export const theme = ref<ThemeMode>(load())

function apply(mode: ThemeMode): void {
  const root = document.documentElement
  if (mode === 'system') root.removeAttribute('data-theme')
  else root.setAttribute('data-theme', mode)
}

export function initTheme(): void {
  apply(theme.value)
  watch(theme, (mode) => {
    apply(mode)
    try {
      if (mode === 'system') localStorage.removeItem(KEY)
      else localStorage.setItem(KEY, mode)
    } catch {
      // ignored
    }
  })
}
