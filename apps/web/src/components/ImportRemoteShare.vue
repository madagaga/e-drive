<script setup lang="ts">
import { ref } from 'vue'
import { describeError } from '../api/client'
import { addRemoteDisk, type RemoteDisk } from '../api/federation'
import { addRemoteDiskLocally } from '../composables/useRemoteDisks'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/federation'
import { looksLikeShareLink } from '../lib/federation'
import { remoteUrl } from '../router/routes'
import { navigate } from '../router/useRoute'
import SettingsCard from './settings/SettingsCard.vue'

// Import > "Add a share from another e-drive": paste the /p/<token> address of a link another e-drive made open to
// e-drives. This instance claims it (the link is used up) and the share shows up in the Drive as a remote disk.
const url = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const added = ref<RemoteDisk | null>(null)

async function add(): Promise<void> {
  if (busy.value) return
  const raw = url.value.trim()
  if (raw === '') {
    error.value = t('fed.import.empty')
    return
  }
  busy.value = true
  error.value = null
  added.value = null
  try {
    const d = await addRemoteDisk(raw)
    addRemoteDiskLocally(d)
    added.value = d
    url.value = ''
    pushToast(t('fed.import.added', { name: d.name }), { kind: 'success' })
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

function open(): void {
  if (added.value) navigate(remoteUrl(added.value.id))
}
</script>

<template>
  <SettingsCard :title="t('fed.import.title')" :description="t('fed.import.desc')">
    <form class="form" novalidate @submit.prevent="add">
      <div class="field">
        <label for="fed-url">{{ t('fed.import.label') }}</label>
        <div class="row">
          <input
            id="fed-url"
            v-model="url"
            class="input"
            type="url"
            inputmode="url"
            autocomplete="off"
            spellcheck="false"
            :placeholder="t('fed.import.placeholder')"
            :aria-invalid="url !== '' && !looksLikeShareLink(url) ? 'true' : undefined"
          />
          <button type="submit" class="btn btn-primary" :disabled="busy">{{ busy ? t('fed.import.adding') : t('fed.import.add') }}</button>
        </div>
      </div>
      <p v-if="error" class="alert alert-error" role="alert">{{ error }}</p>
      <p v-if="added" class="done" role="status">
        {{ t('fed.import.added', { name: added.name }) }}
        <button type="button" class="btn" @click="open">{{ t('fed.import.open') }}</button>
      </p>
    </form>
  </SettingsCard>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.row {
  display: flex;
  gap: 8px;
}
.row .input {
  flex: 1;
  min-width: 0;
}
.done {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 0;
  font-size: 14px;
}
</style>
