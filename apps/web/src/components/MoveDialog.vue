<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { describeError } from '../api/client'
import { listNodes } from '../api/spaces'
import type { FsNode } from '../api/types'
import { t } from '../i18n/dialogs'
import { crumbs, isSameOrDescendant, parentOf } from '../lib/paths'
import AppDialog from './AppDialog.vue'
import Icon from './Icon.vue'

// Folder picker for "Move to...": browses the folders of one space.
const props = defineProps<{
  spaceId: string
  spaceName: string
  /** Items being moved. */
  items: FsNode[]
  /** Folder shown first (the current folder). */
  start: string
  action: (destination: string) => Promise<void>
  /** The folders are those of another space than the items: no folder is forbidden and none is "where they are". */
  crossSpace?: boolean
}>()
const emit = defineEmits<{ close: [] }>()

const cwd = ref(props.start)
const folders = ref<FsNode[]>([])
const loading = ref(false)
const listError = ref<string | null>(null)
const busy = ref(false)
const error = ref<string | null>(null)
let ctrl: AbortController | null = null

/** Folders that cannot be a destination: the moved folders themselves and their descendants. */
const movedFolders = computed(() => (props.crossSpace ? [] : props.items.filter((i) => i.kind === 'folder').map((i) => i.path)))
function forbidden(path: string): boolean {
  return movedFolders.value.some((f) => isSameOrDescendant(path, f))
}

const sameParent = computed(() => !props.crossSpace && props.items.every((i) => parentOf(i.path) === cwd.value))
const canMove = computed(() => !busy.value && !loading.value && !forbidden(cwd.value) && !sameParent.value)
const trail = computed(() => crumbs(cwd.value))

watch(
  cwd,
  async (path) => {
    ctrl?.abort()
    const mine = new AbortController()
    ctrl = mine
    loading.value = true
    listError.value = null
    try {
      const res = await listNodes(props.spaceId, path, mine.signal)
      folders.value = res.items.filter((n) => n.kind === 'folder')
    } catch (e) {
      // fetch aborts are wrapped as NetworkError by the client: ignore when superseded.
      if (mine.signal.aborted) return
      folders.value = []
      listError.value = describeError(e)
    } finally {
      if (!mine.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => ctrl?.abort())

async function confirm(): Promise<void> {
  if (!canMove.value) return
  busy.value = true
  error.value = null
  try {
    await props.action(cwd.value)
    emit('close')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

const heading = computed(() => {
  if (props.crossSpace) {
    return props.items.length === 1
      ? t('moveSpace.one', { name: props.items[0]?.name ?? '', space: props.spaceName })
      : t('moveSpace.many', { count: props.items.length, space: props.spaceName })
  }
  return props.items.length === 1 ? t('move.one', { name: props.items[0]?.name ?? '' }) : t('move.many', { count: props.items.length })
})
</script>

<template>
  <AppDialog :title="heading" :busy="busy" @close="emit('close')">
    <nav class="trail" :aria-label="t('move.trail')">
      <button type="button" class="crumb" :aria-current="cwd === '/' ? 'location' : undefined" @click="cwd = '/'">
        {{ spaceName }}
      </button>
      <template v-for="c in trail" :key="c.path">
        <Icon name="chevronRight" :size="14" />
        <button type="button" class="crumb" :aria-current="c.path === cwd ? 'location' : undefined" @click="cwd = c.path">
          {{ c.name }}
        </button>
      </template>
    </nav>
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    <div v-if="listError" class="alert alert-error" role="alert">{{ listError }}</div>
    <ul class="list" :aria-busy="loading" :aria-label="t('move.subfolders')">
      <li v-if="cwd !== '/'">
        <button type="button" class="row" @click="cwd = parentOf(cwd)">
          <Icon name="arrowLeft" :size="16" />
          <span>{{ t('move.up') }}</span>
        </button>
      </li>
      <li v-for="f in folders" :key="f.id">
        <button type="button" class="row" :disabled="forbidden(f.path)" @click="cwd = f.path">
          <Icon name="folder" :size="18" class="fold" />
          <span class="n">{{ f.name }}</span>
          <Icon name="chevronRight" :size="14" />
        </button>
      </li>
      <li v-if="!loading && !listError && folders.length === 0" class="empty">{{ t('move.noSubfolders') }}</li>
    </ul>
    <template #footer>
      <button type="button" class="btn" @click="emit('close')">{{ t('move.cancel') }}</button>
      <button type="button" class="btn btn-primary" :disabled="!canMove" @click="confirm">
        {{ busy ? t('move.moving') : t('move.here') }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.trail {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  color: var(--color-text-muted);
}
.crumb {
  padding: 4px 6px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-muted);
  font-size: 13px;
}
.crumb:hover {
  background: var(--color-hover);
}
.crumb[aria-current='location'] {
  color: var(--color-text);
  font-weight: 600;
}
.list {
  height: 240px;
  margin: 0;
  padding: 4px;
  overflow: auto;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 38px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  font-size: 13px;
  text-align: left;
}
.row:hover:not(:disabled) {
  background: var(--color-hover);
}
.row:disabled {
  opacity: 0.45;
}
.n {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fold {
  color: var(--color-accent);
}
.empty {
  padding: 12px;
  color: var(--color-text-muted);
  font-size: 13px;
}
</style>
