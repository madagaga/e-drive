<script setup lang="ts">
import { computed, ref } from 'vue'
import { describeError } from '../api/client'
import { createLink } from '../api/links'
import type { LinkRole, ShareLink } from '../api/types'
import { t as tf } from '../i18n/federation'
import { pushToast } from '../composables/useToasts'
import { endOfDay, EXPIRY_PRESETS, expiryIn, localDay } from '../lib/links'
import { t } from '../i18n/links'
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
const allowFederation = ref(false)
const role = ref<LinkRole>('viewer')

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
    error.value = t('linkShare.noExpiry')
    return
  }
  if (usePassword.value && allowFederation.value) {
    error.value = tf('fed.federationPassword')
    return
  }
  if (usePassword.value && password.value.length < 8) {
    error.value = t('linkShare.shortPassword')
    return
  }
  if (limitDownloads.value && (!Number.isInteger(maxDownloads.value) || maxDownloads.value < 1)) {
    error.value = t('linkShare.badLimit')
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
      ...(allowFederation.value ? { allow_federation: true, role: role.value } : {}),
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
    pushToast(t('links.copied'), { kind: 'success' })
  } catch {
    // Clipboard unavailable (insecure context): select the field so that Ctrl+C works.
    document.getElementById('share-url')?.focus()
    ;(document.getElementById('share-url') as HTMLInputElement | null)?.select()
  }
}
</script>

<template>
  <AppDialog :title="created ? t('linkShare.created') : t('linkShare.title', { name: node.name })" :busy="busy" @close="emit('close')">
    <template v-if="created">
      <p class="note">
        <template v-if="created.allow_federation">
          {{ t('linkShare.accessFederation', { target: isFolder ? t('linkShare.theFolder') : t('linkShare.theFile') }) }}
        </template>
        <template v-else>
        {{
          t('linkShare.access', {
            action: created.allow_download ? t('linkShare.actionViewDownload') : t('linkShare.actionView'),
            target: isFolder ? t('linkShare.theFolder') : t('linkShare.theFile'),
            after: created.has_password ? t('linkShare.afterPassword') : '',
          })
        }}
        </template>
        {{ t('linkShare.shownOnce') }}
      </p>
      <div class="urlrow">
        <input id="share-url" class="input" type="text" readonly :value="created.url" :aria-label="t('linkShare.address')" @focus="($event.target as HTMLInputElement).select()" />
        <button type="button" class="btn btn-primary" @click="copy"><Icon name="copy" :size="16" />{{ copied ? t('linkShare.copied') : t('linkShare.copy') }}</button>
      </div>
    </template>
    <form v-else id="share-form" class="form" novalidate @submit.prevent="submit">
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>

      <div class="field">
        <label for="share-expiry">{{ t('linkShare.expires') }}</label>
        <div class="inline">
          <select id="share-expiry" v-model="preset" class="input">
            <option v-for="p in EXPIRY_PRESETS" :key="p.days" :value="p.days">{{ t('linkShare.expiresIn', { label: p.label }) }}</option>
            <option value="custom">{{ t('linkShare.onDate') }}</option>
          </select>
          <input v-if="preset === 'custom'" v-model="customDay" class="input" type="date" :aria-label="t('linkShare.expiryDate')" :min="localDay(expiryIn(1))" />
        </div>
      </div>

      <div class="field">
        <label class="check"><input v-model="usePassword" type="checkbox" :disabled="allowFederation" /> {{ t('linkShare.protect') }}</label>
        <input
          v-if="usePassword"
          v-model="password"
          class="input"
          type="password"
          autocomplete="new-password"
          :placeholder="t('linkShare.minChars')"
          :aria-label="t('linkShare.passwordAria')"
          maxlength="256"
        />
      </div>

      <div class="field">
        <label class="check"><input v-model="limitDownloads" type="checkbox" /> {{ t('linkShare.limit') }}</label>
        <input v-if="limitDownloads" v-model.number="maxDownloads" class="input narrow" type="number" min="1" max="1000000" :aria-label="t('linkShare.maxAria')" />
      </div>

      <div class="field">
        <label class="check"><input v-model="allowDownload" type="checkbox" /> {{ t('linkShare.allow') }}</label>
        <p class="hint">
          {{ t('linkShare.viewHint', { target: isFolder ? t('linkShare.theFiles') : t('linkShare.theFile') }) }}
        </p>
      </div>

      <div class="field">
        <label class="check"><input v-model="allowFederation" type="checkbox" :disabled="usePassword" /> {{ tf('fed.allow') }}</label>
        <p class="hint">{{ tf('fed.allowHint') }}</p>
        <template v-if="allowFederation">
          <label for="share-role">{{ tf('fed.role') }}</label>
          <select id="share-role" v-model="role" class="input">
            <option value="viewer">{{ tf('fed.role.viewer') }}</option>
            <option v-if="isFolder" value="editor">{{ tf('fed.role.editor') }}</option>
          </select>
        </template>
      </div>
    </form>
    <template #footer>
      <template v-if="created">
        <button type="button" class="btn btn-primary" @click="emit('close')">{{ t('linkShare.done') }}</button>
      </template>
      <template v-else>
        <button type="button" class="btn" @click="emit('close')">{{ t('linkShare.cancel') }}</button>
        <button type="submit" form="share-form" class="btn btn-primary" :disabled="busy">
          {{ busy ? t('linkShare.creating') : t('linkShare.create') }}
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
