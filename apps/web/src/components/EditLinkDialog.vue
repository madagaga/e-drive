<script setup lang="ts">
import { ref } from 'vue'
import { describeError } from '../api/client'
import { updateLink, type UpdateLinkInput } from '../api/links'
import type { LinkRole, ShareLink } from '../api/types'
import { t as tf } from '../i18n/federation'
import { endOfDay, localDay } from '../lib/links'
import { t } from '../i18n/links'
import AppDialog from './AppDialog.vue'

// Changes the options of a link: expiry (also to bring an expired link back), download limit, password,
// and whether files can be downloaded. The address itself never changes here.
const props = defineProps<{ link: ShareLink }>()
const emit = defineEmits<{ close: []; saved: [link: ShareLink] }>()

const day = ref(localDay(props.link.expires_at))
const limit = ref(props.link.max_downloads > 0 ? props.link.max_downloads : null as number | null)
const allowDownload = ref(props.link.allow_download)
const allowFederation = ref(props.link.allow_federation)
const role = ref<LinkRole>(props.link.role)
type PasswordMode = 'keep' | 'set' | 'remove'
const passwordMode = ref<PasswordMode>('keep')
const password = ref('')

const busy = ref(false)
const error = ref<string | null>(null)

async function submit(): Promise<void> {
  if (busy.value) return
  const patch: UpdateLinkInput = {}
  if (day.value !== localDay(props.link.expires_at)) {
    const exp = endOfDay(day.value)
    if (exp === null) {
      error.value = t('linkEdit.noExpiry')
      return
    }
    patch.expires_at = exp
  }
  const wanted = limit.value ?? 0
  if (!Number.isInteger(wanted) || wanted < 0) {
    error.value = t('linkEdit.badLimit')
    return
  }
  if (wanted !== props.link.max_downloads) patch.max_downloads = wanted
  if (allowDownload.value !== props.link.allow_download) patch.allow_download = allowDownload.value
  if (allowFederation.value !== props.link.allow_federation) patch.allow_federation = allowFederation.value
  if (allowFederation.value && role.value !== props.link.role) patch.role = role.value
  if (allowFederation.value && (passwordMode.value === 'set' || (props.link.has_password && passwordMode.value === 'keep'))) {
    error.value = tf('fed.federationPassword')
    return
  }
  if (passwordMode.value === 'set') {
    if (password.value.length < 8) {
      error.value = t('linkEdit.shortPassword')
      return
    }
    patch.password = password.value
  } else if (passwordMode.value === 'remove') patch.password = ''
  if (Object.keys(patch).length === 0) {
    emit('close')
    return
  }
  busy.value = true
  error.value = null
  try {
    emit('saved', await updateLink(props.link.id, patch))
    emit('close')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog :title="t('linkEdit.title', { name: link.name })" :busy="busy" @close="emit('close')">
    <form id="edit-link-form" class="form" novalidate @submit.prevent="submit">
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
      <div class="field">
        <label for="edit-expiry">{{ t('linkEdit.expires') }}</label>
        <input id="edit-expiry" v-model="day" class="input" type="date" />
      </div>
      <div class="field">
        <label for="edit-limit">{{ t('linkEdit.limit') }}</label>
        <input id="edit-limit" v-model.number="limit" class="input narrow" type="number" min="1" max="1000000" :placeholder="t('linkEdit.none')" />
        <p class="hint">{{ t('linkEdit.used', { count: link.downloads }) }}</p>
      </div>
      <div class="field">
        <label class="check"><input v-model="allowDownload" type="checkbox" /> {{ t('linkEdit.allow') }}</label>
      </div>
      <div class="field">
        <label class="check"><input v-model="allowFederation" type="checkbox" /> {{ tf('fed.allow') }}</label>
        <p class="hint">{{ tf('fed.allowHint') }}</p>
        <template v-if="allowFederation">
          <label for="edit-role">{{ tf('fed.role') }}</label>
          <select id="edit-role" v-model="role" class="input">
            <option value="viewer">{{ tf('fed.role.viewer') }}</option>
            <option v-if="link.kind === 'folder'" value="editor">{{ tf('fed.role.editor') }}</option>
          </select>
        </template>
      </div>
      <fieldset class="field pw">
        <legend class="label">{{ t('linkEdit.password') }}</legend>
        <label class="check"><input v-model="passwordMode" type="radio" value="keep" /> {{ link.has_password ? t('linkEdit.keep') : t('linkEdit.noPassword') }}</label>
        <label class="check"><input v-model="passwordMode" type="radio" value="set" /> {{ link.has_password ? t('linkEdit.setNew') : t('linkEdit.protect') }}</label>
        <input v-if="passwordMode === 'set'" v-model="password" class="input" type="password" autocomplete="new-password" :placeholder="t('linkEdit.minChars')" :aria-label="t('linkEdit.newPassword')" maxlength="256" />
        <label v-if="link.has_password" class="check"><input v-model="passwordMode" type="radio" value="remove" /> {{ t('linkEdit.remove') }}</label>
      </fieldset>
    </form>
    <template #footer>
      <button type="button" class="btn" @click="emit('close')">{{ t('linkEdit.cancel') }}</button>
      <button type="submit" form="edit-link-form" class="btn btn-primary" :disabled="busy">{{ busy ? t('linkEdit.saving') : t('linkEdit.save') }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.narrow {
  max-width: 160px;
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
.pw {
  margin: 0;
  padding: 0;
  border: none;
}
</style>
