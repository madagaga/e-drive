<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { describeError } from '../../api/client'
import { createFolder, listNodes } from '../../api/spaces'
import type { FsNode, Space } from '../../api/types'
import { t } from '../../i18n/import'
import { crumbs, parentOf } from '../../lib/paths'
import { canDeleteArchives, type ImportForm } from '../../lib/imports'
import { settingsUrl } from '../../router/routes'
import { useRoute } from '../../router/useRoute'
import Icon from '../Icon.vue'

// The destination part of the import wizard: one folder (a space and a path in it) that receives the files as they are.
const props = defineProps<{ form: ImportForm; spaces: Space[]; disabled: boolean; importWritable: boolean }>()

const { onLinkClick } = useRoute()
const writable = computed(() => props.spaces.filter((s) => s.status === 'active' && !s.read_only))
// Only archives can be deleted, and only when the server can write in the import folder.
const canDelete = computed(() => canDeleteArchives(props.form, props.importWritable))
const space = computed(() => props.spaces.find((s) => s.id === props.form.space) ?? null)

// The form keeps the folder without a leading slash ('' = root of the space); the browser works with "/a/b".
const cwd = ref(props.form.folder === '' ? '/' : '/' + props.form.folder.replace(/^\/+/, ''))
const folders = ref<FsNode[]>([])
const loading = ref(false)
const listError = ref<string | null>(null)
let ctrl: AbortController | null = null

const trail = computed(() => crumbs(cwd.value))
const target = computed(() => (space.value ? [space.value.name, ...trail.value.map((c) => c.name)].join(' / ') : ''))

watch(
  cwd,
  (p) => {
    props.form.folder = p === '/' ? '' : p.slice(1)
  },
  { immediate: true },
)

watch(
  () => [props.form.space, cwd.value] as const,
  async ([id, path]) => {
    ctrl?.abort()
    if (id === '') {
      folders.value = []
      loading.value = false
      listError.value = null
      return
    }
    const mine = new AbortController()
    ctrl = mine
    loading.value = true
    listError.value = null
    try {
      const res = await listNodes(id, path, mine.signal)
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

// Another space starts again at its root.
watch(
  () => props.form.space,
  () => {
    cwd.value = '/'
    cancelCreate()
  },
)

onBeforeUnmount(() => ctrl?.abort())

// ---- New folder -------------------------------------------------------------------------------

const creating = ref(false)
const newName = ref('')
const createBusy = ref(false)
const createError = ref<string | null>(null)

function startCreate(): void {
  creating.value = true
  newName.value = ''
  createError.value = null
}

function cancelCreate(): void {
  creating.value = false
  createError.value = null
}

async function submitCreate(): Promise<void> {
  const name = newName.value.trim()
  if (name === '' || createBusy.value || props.form.space === '') return
  createBusy.value = true
  createError.value = null
  try {
    const node = await createFolder(props.form.space, cwd.value, name)
    creating.value = false
    cwd.value = node.path
  } catch (e) {
    createError.value = describeError(e)
  } finally {
    createBusy.value = false
  }
}
</script>

<template>
  <div class="root">
    <div v-if="writable.length === 0" class="alert alert-warn" role="status">
      <Icon name="alert" />
      <span>
        {{ t('importDest.noSpace') }} {{ t('importDest.createIn') }}
        <a :href="settingsUrl('spaces')" @click="onLinkClick($event, settingsUrl('spaces'))">{{ t('importDest.createLink') }}</a>{{ t('importDest.createAfter') }}
      </span>
    </div>

    <select v-model="form.space" class="input space" :aria-label="t('importDest.space')" :disabled="disabled">
      <option value="">{{ t('importDest.chooseSpace') }}</option>
      <option v-for="s in writable" :key="s.id" :value="s.id">{{ s.name }}</option>
    </select>

    <template v-if="space">
      <nav class="trail" :aria-label="t('importDest.trail')">
        <button type="button" class="crumb" :aria-current="cwd === '/' ? 'location' : undefined" :disabled="disabled" @click="cwd = '/'">
          {{ space.name }}
        </button>
        <template v-for="c in trail" :key="c.path">
          <Icon name="chevronRight" :size="14" />
          <button type="button" class="crumb" :aria-current="c.path === cwd ? 'location' : undefined" :disabled="disabled" @click="cwd = c.path">
            {{ c.name }}
          </button>
        </template>
      </nav>

      <div v-if="listError" class="alert alert-error" role="alert">{{ listError }}</div>
      <ul class="list" :aria-busy="loading" :aria-label="t('importDest.subfolders')">
        <li v-if="cwd !== '/'">
          <button type="button" class="row" :disabled="disabled" @click="cwd = parentOf(cwd)">
            <Icon name="arrowLeft" :size="16" />
            <span>{{ t('importDest.up') }}</span>
          </button>
        </li>
        <li v-for="f in folders" :key="f.id">
          <button type="button" class="row" :disabled="disabled" @click="cwd = f.path">
            <Icon name="folder" :size="18" class="fold" />
            <span class="n">{{ f.name }}</span>
            <Icon name="chevronRight" :size="14" />
          </button>
        </li>
        <li v-if="!loading && !listError && folders.length === 0" class="empty">{{ t('importDest.noSubfolders') }}</li>
      </ul>

      <form v-if="creating" class="create" @submit.prevent="submitCreate">
        <input v-model="newName" class="input" type="text" :aria-label="t('importDest.newFolderName')" :placeholder="t('importDest.folderName')" spellcheck="false" :disabled="createBusy" autofocus />
        <button type="submit" class="btn btn-primary" :disabled="createBusy || newName.trim() === ''">{{ createBusy ? t('importDest.creating') : t('importDest.create') }}</button>
        <button type="button" class="btn" :disabled="createBusy" @click="cancelCreate">{{ t('importDest.cancel') }}</button>
      </form>
      <div v-else class="btns">
        <button type="button" class="btn" :disabled="disabled" @click="startCreate">
          <Icon name="folderPlus" :size="16" />
          {{ t('importDest.newFolder') }}
        </button>
      </div>
      <div v-if="createError" class="alert alert-error" role="alert">{{ createError }}</div>

      <p class="target">{{ t('importDest.target', { target }) }}</p>
    </template>

    <p class="hint">
      {{ t('importDest.hint') }}
    </p>

    <label v-if="canDelete" class="radio del">
      <input v-model="form.deleteArchives" type="checkbox" :disabled="disabled" />
      <span>{{ t('importDest.deleteArchives') }}</span>
    </label>
  </div>
</template>

<style scoped>
.root {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.alert {
  align-items: center;
}
.space {
  height: 36px;
  max-width: 360px;
  font-size: 13px;
}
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
.crumb:hover:not(:disabled) {
  background: var(--color-hover);
}
.crumb[aria-current='location'] {
  color: var(--color-text);
  font-weight: 600;
}
.list {
  height: 220px;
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
.create {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.create .input {
  flex: 1;
  min-width: 160px;
  height: 36px;
}
.btns {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.target {
  margin: 0;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.radio {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.radio input {
  width: 16px;
  height: 16px;
  accent-color: var(--color-accent);
}
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.del small {
  color: var(--color-text-muted);
}
</style>
