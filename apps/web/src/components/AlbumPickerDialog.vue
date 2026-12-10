<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { addToAlbum, createAlbum, listAlbums } from '../api/albums'
import { describeError } from '../api/client'
import type { Album, NodeRef } from '../api/types'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/dialogs'
import AppDialog from './AppDialog.vue'
import Icon from './Icon.vue'
import NodeThumb from './NodeThumb.vue'

// "Add to album…": pick an album, or create one on the spot. The files are only referenced by the album; they
// do not move.
const props = defineProps<{ items: NodeRef[] }>()
const emit = defineEmits<{ close: []; added: [album: Album] }>()

const albums = shallowRef<Album[] | null>(null)
const loadError = ref<string | null>(null)
const name = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const input = ref<HTMLInputElement | null>(null)

onMounted(async () => {
  try {
    albums.value = await listAlbums()
  } catch (e) {
    loadError.value = describeError(e)
    albums.value = []
  }
})

async function pick(a: Album): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = null
  try {
    const added = await addToAlbum(a.id, props.items)
    const many = props.items.length > 1
    pushToast(
      added === 0
        ? t('albumPicker.already', { name: a.name })
        : many
          ? t('albumPicker.addedMany', { count: props.items.length, name: a.name })
          : t('albumPicker.added', { name: a.name }),
      { kind: 'success' },
    )
    emit('added', a)
    emit('close')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function create(): Promise<void> {
  const n = name.value.trim()
  if (busy.value) return
  if (n === '') {
    error.value = t('albumPicker.needName')
    input.value?.focus()
    return
  }
  busy.value = true
  error.value = null
  try {
    const a = await createAlbum(n, props.items)
    pushToast(
      props.items.length > 1
        ? t('albumPicker.addedNewMany', { count: props.items.length, name: a.name })
        : t('albumPicker.addedNew', { name: a.name }),
      { kind: 'success' },
    )
    emit('added', a)
    emit('close')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog :title="t('albumPicker.title')" :busy="busy" @close="emit('close')">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    <form class="new" novalidate @submit.prevent="create">
      <label for="album-name" class="visually-hidden">{{ t('albumPicker.nameLabel') }}</label>
      <input id="album-name" ref="input" v-model="name" class="input" type="text" autocomplete="off" :placeholder="t('albumPicker.placeholder')" maxlength="200" />
      <button type="submit" class="btn btn-primary" :disabled="busy"><Icon name="plus" :size="16" />{{ t('albumPicker.create') }}</button>
    </form>
    <p v-if="albums === null" class="muted" aria-busy="true">{{ t('albumPicker.loading') }}</p>
    <p v-else-if="loadError" class="muted">{{ loadError }}</p>
    <p v-else-if="albums.length === 0" class="muted">{{ t('albumPicker.none') }}</p>
    <ul v-else class="list">
      <li v-for="a in albums" :key="a.id">
        <button type="button" class="row" :disabled="busy" @click="pick(a)">
          <span class="cover">
            <NodeThumb v-if="a.cover" :space-id="a.cover.space_id" :node-id="a.cover.id" :media="a.cover" />
            <Icon v-else name="album" :size="20" />
          </span>
          <span class="meta">
            <span class="title">{{ a.name }}</span>
            <span class="muted">{{ t('albumPicker.count', { count: a.count }) }}</span>
          </span>
        </button>
      </li>
    </ul>
  </AppDialog>
</template>

<style scoped>
.new {
  display: flex;
  gap: 8px;
}
.new .input {
  flex: 1;
  min-width: 0;
}
.list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 320px;
  margin: 0;
  padding: 0;
  overflow: auto;
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 6px 8px;
  border: none;
  border-radius: var(--radius-input);
  background: transparent;
  color: inherit;
  text-align: left;
}
.row:hover:not(:disabled) {
  background: var(--color-hover);
}
.cover {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 44px;
  height: 44px;
  overflow: hidden;
  border-radius: var(--radius-sm);
  background: var(--color-surface-3);
  color: var(--color-text-muted);
}
.meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.title {
  overflow: hidden;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
</style>