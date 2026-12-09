import { computed, readonly, ref } from 'vue'
import { createSpace as apiCreateSpace, listSpaces } from '../api/spaces'
import type { CreateSpaceRequest, Space, SpaceStatus } from '../api/types'

const spaces = ref<Space[]>([])
const loaded = ref(false)
const loadError = ref<string | null>(null)

const LAST_KEY = 'e-drive.lastSpace'

export async function loadSpaces(): Promise<void> {
  try {
    spaces.value = await listSpaces()
    loadError.value = null
  } catch (e) {
    loadError.value = e instanceof Error ? e.message : 'Failed to load spaces'
  } finally {
    loaded.value = true
  }
}

export async function createSpace(body: CreateSpaceRequest): Promise<Space> {
  const s = await apiCreateSpace(body)
  spaces.value = [...spaces.value, s]
  return s
}

/** Keeps the sidebar badge in sync with the status reported by a listing or a scan. */
export function setSpaceStatus(id: string, status: SpaceStatus): void {
  const i = spaces.value.findIndex((s) => s.id === id)
  const cur = spaces.value[i]
  if (cur && cur.status !== status) {
    spaces.value = spaces.value.map((s) => (s.id === id ? { ...s, status } : s))
  }
}

export function rememberSpace(id: string): void {
  try {
    localStorage.setItem(LAST_KEY, id)
  } catch {
    // storage unavailable
  }
}

export function preferredSpaceId(): string | null {
  let last: string | null = null
  try {
    last = localStorage.getItem(LAST_KEY)
  } catch {
    // storage unavailable
  }
  if (last && spaces.value.some((s) => s.id === last)) return last
  return spaces.value[0]?.id ?? null
}

export function useSpaces() {
  const byId = computed(() => new Map(spaces.value.map((s) => [s.id, s])))
  return {
    spaces: readonly(spaces),
    loaded: readonly(loaded),
    loadError: readonly(loadError),
    byId,
    loadSpaces,
    createSpace,
  }
}
