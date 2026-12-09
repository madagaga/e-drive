<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ApiError, describeError } from '../api/client'
import { listMounts, type Mount } from '../api/spaces'
import type { Space } from '../api/types'
import { createSpace } from '../composables/useSpaces'
import AppDialog from './AppDialog.vue'

const emit = defineEmits<{ close: []; created: [space: Space] }>()

const name = ref('')
const mounts = ref<Mount[] | null>(null)
const selected = ref<string>('')
const busy = ref(false)
const error = ref<string | null>(null)
const nameEdited = ref(false)

const free = computed(() => (mounts.value ?? []).filter((m) => m.space_id === null))
const valid = computed(() => name.value.trim() !== '' && selected.value !== '')

onMounted(async () => {
  try {
    mounts.value = await listMounts()
    const first = free.value[0]
    if (first) pick(first)
  } catch (e) {
    mounts.value = []
    error.value = describeError(e)
  }
})

function pick(m: Mount): void {
  if (m.space_id !== null) return
  selected.value = m.name
  if (!nameEdited.value) name.value = m.name
}

function message(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.status === 400) return 'The server refused this folder.'
    if (e.status === 404) return 'That folder no longer exists.'
    if (e.status === 409) return 'That folder is already used by (or overlaps) another space.'
  }
  return describeError(e)
}

async function submit(): Promise<void> {
  if (!valid.value || busy.value) return
  busy.value = true
  error.value = null
  try {
    const space = await createSpace({ name: name.value.trim(), root: selected.value })
    emit('created', space)
    emit('close')
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog title="Add a space" :busy="busy" @close="emit('close')">
    <form id="create-space" class="form" novalidate @submit.prevent="submit">
      <p class="note">
        A space adopts an existing folder as it is: nothing is moved or written in it. Folders listed here are the
        mount points of the server data directory.
      </p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>

      <fieldset class="field mounts">
        <legend>Folder</legend>
        <p v-if="mounts === null" class="muted">Loading…</p>
        <p v-else-if="mounts.length === 0" class="muted">
          No folder found in the data directory. Mount a disk or a share there (or add a link to a folder), then
          reopen this dialog.
        </p>
        <ul v-else class="list" role="radiogroup" aria-label="Mount points">
          <li v-for="m in mounts" :key="m.name">
            <label class="mount" :class="{ used: m.space_id !== null, on: selected === m.name }">
              <input
                type="radio"
                name="mount"
                :value="m.name"
                :checked="selected === m.name"
                :disabled="m.space_id !== null"
                @change="pick(m)"
              />
              <span class="mname">{{ m.name }}</span>
              <span class="mpath" :title="m.path">{{ m.path }}</span>
              <span v-if="m.space_id !== null" class="chip">In use</span>
            </label>
          </li>
        </ul>
      </fieldset>

      <div class="field">
        <label for="sp-name">Name</label>
        <input
          id="sp-name"
          v-model="name"
          class="input"
          type="text"
          maxlength="100"
          autocomplete="off"
          @input="nameEdited = true"
        />
      </div>
    </form>
    <template #footer>
      <button type="button" class="btn" @click="emit('close')">Cancel</button>
      <button type="submit" form="create-space" class="btn btn-primary" :disabled="!valid || busy">
        {{ busy ? 'Adding…' : 'Add space' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.note,
.muted {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.mounts {
  margin: 0;
  padding: 0;
  border: none;
}
.mounts legend {
  margin-bottom: 6px;
  padding: 0;
  font-size: 13px;
  font-weight: 500;
}
.list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 240px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.mount {
  display: grid;
  grid-template-columns: auto auto 1fr auto;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  cursor: pointer;
}
.mount.on {
  border-color: var(--color-accent);
}
.mount.used {
  cursor: default;
  opacity: 0.55;
}
.mname {
  font-weight: 500;
}
.mpath {
  min-width: 0;
  overflow: hidden;
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--color-text-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chip {
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--color-surface-2);
  font-size: 11px;
}
</style>
