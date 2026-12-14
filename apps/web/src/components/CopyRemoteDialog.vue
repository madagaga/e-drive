<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { describeError } from '../api/client'
import { cancelRemoteCopy, getRemoteCopy, startRemoteCopy, type CopyJob } from '../api/federation'
import { useSpaces } from '../composables/useSpaces'
import { t } from '../i18n/federation'
import { copyStatusText, isFinished } from '../lib/federation'
import { copyErrorText } from '../lib/serverReasons'
import AppDialog from './AppDialog.vue'

// "Copy to my e-drive": an explicit background job that copies files or folders of a remote disk into one of the
// spaces. Files the space already holds (same content) are skipped. The copies belong to this e-drive.
const props = defineProps<{ diskId: string; paths: string[]; label: string }>()
const emit = defineEmits<{ close: []; finished: [job: CopyJob] }>()

const { spaces } = useSpaces()
const writable = computed(() => spaces.value.filter((s) => s.status === 'active' && !s.read_only))
const spaceId = ref(writable.value[0]?.id ?? '')
const folder = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const job = ref<CopyJob | null>(null)
let timer: ReturnType<typeof setTimeout> | null = null
let stopped = false

onBeforeUnmount(() => {
  stopped = true
  if (timer) clearTimeout(timer)
})

async function poll(id: string): Promise<void> {
  if (stopped) return
  try {
    job.value = await getRemoteCopy(id)
  } catch (e) {
    error.value = describeError(e)
    return
  }
  if (isFinished(job.value)) {
    emit('finished', job.value)
    return
  }
  timer = setTimeout(() => void poll(id), 1000)
}

async function start(): Promise<void> {
  if (busy.value || !spaceId.value) return
  busy.value = true
  error.value = null
  try {
    job.value = await startRemoteCopy(props.diskId, props.paths, spaceId.value, folder.value.trim().replace(/^\/+|\/+$/g, ''))
    void poll(job.value.id)
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function cancel(): Promise<void> {
  if (!job.value) return
  try {
    await cancelRemoteCopy(job.value.id)
  } catch (e) {
    error.value = describeError(e)
  }
}
</script>

<template>
  <AppDialog :title="t('fed.copy.title')" :busy="busy" @close="emit('close')">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    <template v-if="!job">
      <p class="note">{{ t('fed.copy.what', { name: label }) }}</p>
      <p v-if="writable.length === 0" class="note">{{ t('fed.copy.noSpace') }}</p>
      <form v-else id="copy-form" class="form" novalidate @submit.prevent="start">
        <div class="field">
          <label for="copy-space">{{ t('fed.copy.space') }}</label>
          <select id="copy-space" v-model="spaceId" class="input">
            <option v-for="s in writable" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </div>
        <div class="field">
          <label for="copy-folder">{{ t('fed.copy.folder') }}</label>
          <input id="copy-folder" v-model="folder" class="input" type="text" autocomplete="off" />
          <p class="hint">{{ t('fed.copy.folderHint') }}</p>
        </div>
        <p class="hint">{{ t('fed.copy.hint') }}</p>
      </form>
    </template>
    <div v-else class="progress" role="status" aria-live="polite">
      <p class="note">{{ copyStatusText(job) }}</p>
      <p v-if="job.state === 'done' && job.failed > 0" class="note">{{ copyErrorText(job) }}</p>
    </div>
    <template #footer>
      <template v-if="!job">
        <button type="button" class="btn" @click="emit('close')">{{ t('fed.copy.close') }}</button>
        <button type="submit" form="copy-form" class="btn btn-primary" :disabled="busy || !spaceId">{{ t('fed.copy.start') }}</button>
      </template>
      <template v-else>
        <button v-if="!isFinished(job)" type="button" class="btn" @click="cancel">{{ t('fed.copy.cancel') }}</button>
        <button type="button" class="btn btn-primary" @click="emit('close')">{{ t('fed.copy.close') }}</button>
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
  margin: 0 0 12px;
  font-size: 14px;
  line-height: 1.5;
}
.hint {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-muted);
}
</style>
