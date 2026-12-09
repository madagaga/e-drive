<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { describeError } from '../../api/client'
import { cancelImport, getImports, startImport, type ImportJob } from '../../api/imports'
import { listSpaces } from '../../api/spaces'
import { useLoader } from '../../composables/useLoader'
import { pushToast } from '../../composables/useToasts'
import { buildRequest, defaultForm, formFromJob, progressLine, progressPercent, validateImportForm } from '../../lib/imports'
import Icon from '../Icon.vue'
import ImportForm from './ImportForm.vue'
import ImportHistory from './ImportHistory.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader(getImports)
const { data: spaces } = useLoader(listSpaces)

const form = reactive(defaultForm())
const busy = ref(false)
const actionError = ref<string | null>(null)

// Without an import folder, the data folder is the place to look.
watch(
  () => data.value?.settings.import_dir,
  (dir) => {
    if (dir === null) form.root = 'data'
  },
  { once: true },
)

// While a job runs the figures are read again every two seconds; an idle server is left alone.
let timer: ReturnType<typeof setInterval> | null = null
watch(
  () => data.value?.running != null,
  (running) => {
    if (running && timer === null) timer = setInterval(() => void reload(), 2000)
    if (!running && timer !== null) {
      clearInterval(timer)
      timer = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (timer !== null) clearInterval(timer)
})

const running = computed(() => data.value?.running ?? null)
const percent = computed(() => (running.value ? progressPercent(running.value) : null))

async function start(dryRun: boolean): Promise<void> {
  const allowHttp = data.value?.settings.allow_http ?? false
  const problem = validateImportForm(form, allowHttp)
  if (problem) {
    actionError.value = problem
    return
  }
  busy.value = true
  actionError.value = null
  try {
    await startImport(buildRequest(form, dryRun))
    pushToast(dryRun ? 'Simulation started' : 'Import started', { kind: 'success' })
    await reload()
  } catch (e) {
    actionError.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function stop(): Promise<void> {
  busy.value = true
  actionError.value = null
  try {
    await cancelImport()
    await reload()
  } catch (e) {
    actionError.value = describeError(e)
  } finally {
    busy.value = false
  }
}

/** A simulation that looked right becomes the form of the real import. */
function reuse(job: ImportJob): void {
  Object.assign(form, formFromJob(job))
  pushToast('The form is filled in as for the simulation: press Import.', { kind: 'success' })
  window.scrollTo?.({ top: 0 })
}
</script>

<template>
  <TabHeader title="Import" description="Bring in your Google Photos and Google Drive from a Takeout." />

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">Try again</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">Loading…</p>

  <template v-if="data">
    <SettingsCard title="Good to know">
      <ul class="notes">
        <li>
          Ask Google for your data at <span class="mono">takeout.google.com</span>, choose <em>Google Photos</em> and <em>Drive</em>, and pick .zip archives of 50 GB at most. Download them all: a Takeout comes in numbered parts.
        </li>
        <li>Put the archives in the import folder of this server (or paste a direct download link). They are read where they are, never extracted to disk.</li>
        <li>An interrupted import is resumed where it stopped. Nothing is ever deleted at Google, and e-drive never asks for your Google password.</li>
      </ul>
    </SettingsCard>

    <SettingsCard v-if="running" :title="running.dry_run ? 'Simulation in progress' : 'Import in progress'">
      <div class="progress" role="status" aria-live="polite">
        <div class="line">
          <Icon name="refresh" :size="16" />
          <span>{{ progressLine(running) }}</span>
        </div>
        <div class="bar" :class="{ indeterminate: percent === null }" aria-hidden="true">
          <span :style="percent === null ? undefined : { width: `${percent}%` }" />
        </div>
      </div>
      <div class="btns">
        <button type="button" class="btn" :disabled="busy" @click="stop"><Icon name="x" :size="16" />Cancel</button>
      </div>
      <p class="hint">A canceled import keeps what it did and can be resumed from the history.</p>
    </SettingsCard>

    <p v-if="actionError" class="err" role="alert">{{ actionError }}</p>
    <ImportForm :form="form" :settings="data.settings" :spaces="spaces ?? []" :busy="busy" :running="running !== null" @start="start" />

    <ImportHistory :jobs="data.jobs" :running="running !== null" @changed="reload()" @reuse="reuse" />

    <SettingsCard title="Google Drive over OAuth" description="Let e-drive fetch the Takeout from your own Google Drive.">
      <p class="hint">
        Not available yet: it needs an OAuth client of your own (a project in the Google Cloud console). Until then, download the archives, or share them with a public link.
      </p>
      <div class="btns"><button type="button" class="btn" disabled>Connect Google Drive</button></div>
    </SettingsCard>
  </template>
</template>

<style scoped>
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.alert {
  align-items: center;
}
.alert .btn {
  margin-left: auto;
}
.notes {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding-left: 18px;
  color: var(--color-text-2);
  font-size: 13px;
  line-height: 1.5;
}
.mono {
  font-family: var(--font-mono);
  font-size: 12px;
}
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.err {
  margin: 0;
  color: var(--color-danger-text);
  font-size: 13px;
}
.btns {
  display: flex;
  gap: 8px;
}
.progress {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-size: 13px;
}
.line {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-wrap: anywhere;
}
.bar {
  height: 4px;
  overflow: hidden;
  border-radius: 2px;
  background: color-mix(in srgb, currentColor 20%, transparent);
}
.bar span {
  display: block;
  height: 100%;
  border-radius: 2px;
  background: currentColor;
  transition: width var(--transition);
}
.bar.indeterminate span {
  width: 35%;
  animation: slide 1.4s ease-in-out infinite;
}
@keyframes slide {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(300%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .bar.indeterminate span {
    animation: none;
  }
}
</style>
