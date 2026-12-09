<script setup lang="ts">
import { computed, ref } from 'vue'
import { describeError } from '../api/client'
import { createLink } from '../api/links'
import type { ShareLink } from '../api/types'
import { pushToast } from '../composables/useToasts'
import { endOfDay, EXPIRY_PRESETS, expiryIn, localDay } from '../lib/links'
import AppDialog from './AppDialog.vue'
import Icon from './Icon.vue'

// "Share link…": creates a public link to a file or folder. The address is shown once, right after creation:
// the server keeps only a hash of it, so it cannot be displayed again (it can be replaced from "Shared links").
const props = defineProps<{ spaceId: string; node: { id: string; name: string; kind: string } }>()
const emit = defineEmits<{ close: []; created: [link: ShareLink] }>()

const isFolder = computed(() => props.node.kind === 'folder')
const preset = ref<number | 'custom'>(7)
const customDay = ref(localDay(expiryIn(14)))
const usePassword = ref(false)
const password = ref('')
const limitDownloads = ref(false)
const maxDownloads = ref(10)
const allowDownload = ref(true)

const busy = ref(false)
const error = ref<string | null>(null)
const created = ref<ShareLink | null>(null)
const copied = ref(false)

function expiry(): string | null {
  return preset.value === 'custom' ? endOfDay(customDay.value) : expiryIn(preset.value)
}

async function submit(): Promise<void> {
  if (busy.value) return
  const exp = expiry()
  if (exp === null) {
    error.value = 'Choose an expiry date.'
    return
  }
  if (usePassword.value && password.value.length < 8) {
    error.value = 'The password must have at least 8 characters.'
    return
  }
  if (limitDownloads.value && (!Number.isInteger(maxDownloads.value) || maxDownloads.value < 1)) {
    error.value = 'The download limit must be a whole number, 1 or more.'
    return
  }
  busy.value = true
  error.value = null
  try {
    created.value = await createLink({
      space_id: props.spaceId,
      node_id: props.node.id,
      expires_at: exp,
      allow_download: allowDownload.value,
      ...(usePassword.value ? { password: password.value } : {}),
      ...(limitDownloads.value ? { max_downloads: maxDownloads.value } : {}),
    })
    password.value = ''
    emit('created', created.value)
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function copy(): Promise<void> {
  const url = created.value?.url
  if (!url) return
  try {
    await navigator.clipboard.writeText(url)
    copied.value = true
    pushToast('Link copied', { kind: 'success' })
  } catch {
    // Clipboard unavailable (insecure context): select the field so that Ctrl+C works.
    document.getElementById('share-url')?.focus()
    ;(document.getElementById('share-url') as HTMLInputElement | null)?.select()
  }
}
</script>

<template>
  <AppDialog :title="created ? 'Link created' : `Share “${node.name}”`" :busy="busy" @close="emit('close')">
    <template v-if="created">
      <p class="note">
        Anyone with this link can {{ created.allow_download ? 'view and download' : 'view' }} {{ isFolder ? 'the folder' : 'the file' }}{{
          created.has_password ? ', after entering the password' : ''
        }}. It is shown only now: copy it before closing. If you lose it, replace the address from “Shared links”.
      </p>
      <div class="urlrow">
        <input id="share-url" class="input" type="text" readonly :value="created.url" aria-label="Link address" @focus="($event.target as HTMLInputElement).select()" />
        <button type="button" class="btn btn-primary" @click="copy"><Icon name="copy" :size="16" />{{ copied ? 'Copied' : 'Copy' }}</button>
      </div>
    </template>
    <form v-else id="share-form" class="form" novalidate @submit.prevent="submit">
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>

      <div class="field">
        <label for="share-expiry">Link expires</label>
        <div class="inline">
          <select id="share-expiry" v-model="preset" class="input">
            <option v-for="p in EXPIRY_PRESETS" :key="p.days" :value="p.days">in {{ p.label }}</option>
            <option value="custom">on a date…</option>
          </select>
          <input v-if="preset === 'custom'" v-model="customDay" class="input" type="date" aria-label="Expiry date" :min="localDay(expiryIn(1))" />
        </div>
      </div>

      <div class="field">
        <label class="check"><input v-model="usePassword" type="checkbox" /> Protect with a password</label>
        <input
          v-if="usePassword"
          v-model="password"
          class="input"
          type="password"
          autocomplete="new-password"
          placeholder="At least 8 characters"
          aria-label="Link password"
          maxlength="256"
        />
      </div>

      <div class="field">
        <label class="check"><input v-model="limitDownloads" type="checkbox" /> Limit the number of downloads</label>
        <input v-if="limitDownloads" v-model.number="maxDownloads" class="input narrow" type="number" min="1" max="1000000" aria-label="Maximum downloads" />
      </div>

      <div class="field">
        <label class="check"><input v-model="allowDownload" type="checkbox" /> Allow downloads</label>
        <p class="hint">
          Without it, visitors can only look at {{ isFolder ? 'the files' : 'the file' }} in their browser (pictures, video, audio, PDF, text).
        </p>
      </div>
    </form>
    <template #footer>
      <template v-if="created">
        <button type="button" class="btn btn-primary" @click="emit('close')">Done</button>
      </template>
      <template v-else>
        <button type="button" class="btn" @click="emit('close')">Cancel</button>
        <button type="submit" form="share-form" class="btn btn-primary" :disabled="busy">
          {{ busy ? 'Creating…' : 'Create link' }}
        </button>
      </template>
    </template>
  </AppDialog>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.note {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-2);
}
.urlrow,
.inline {
  display: flex;
  gap: 8px;
}
.urlrow .input,
.inline .input {
  flex: 1;
  min-width: 0;
}
.narrow {
  max-width: 140px;
}
.check {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
}
.hint {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-muted);
}
</style>
