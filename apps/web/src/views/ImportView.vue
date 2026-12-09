<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { describeError } from '../api/client'
import { cancelImport, getImport, getImports, startImport, type ImportJob } from '../api/imports'
import { listSpaces } from '../api/spaces'
import Icon from '../components/Icon.vue'
import ImportDestination from '../components/import/ImportDestination.vue'
import ImportHistory from '../components/import/ImportHistory.vue'
import ImportProgress from '../components/import/ImportProgress.vue'
import ImportReportView from '../components/import/ImportReportView.vue'
import ImportSourcePicker from '../components/import/ImportSourcePicker.vue'
import SettingsCard from '../components/settings/SettingsCard.vue'
import { importSkipPrepare } from '../composables/usePrefs'
import { useLoader } from '../composables/useLoader'
import { pushToast } from '../composables/useToasts'
import { buildRequest, defaultForm, validateImportDestination, validateImportSource } from '../lib/imports'

// Import: the overview (running job, history) and a five-step wizard. Nothing is written before the last step: step 4
// only checks (a dry run), step 5 imports for real and keeps going on the server if the page is closed. Step 1 is an
// optional how-to for a Google Takeout.

const STEPS = ['Help', 'Source', 'Destination', 'Check', 'Import'] as const

/** A job started by the wizard; `sig` identifies the choices it was started with. */
interface Tracked {
  id: string
  sig: string
}

const { data, loading, error, reload } = useLoader(getImports)
const { data: spaces } = useLoader(listSpaces)

const form = reactive(defaultForm())
const wizard = ref(false)
const step = ref(1)
const busy = ref(false)
const actionError = ref<string | null>(null)

const check = ref<Tracked | null>(null)
const checkJob = shallowRef<ImportJob | null>(null)
const run = ref<Tracked | null>(null)
const runJob = shallowRef<ImportJob | null>(null)

const allowHttp = computed(() => data.value?.settings.allow_http ?? false)
const running = computed(() => data.value?.running ?? null)
const sourceProblem = computed(() => validateImportSource(form, allowHttp.value))
const destinationProblem = computed(() => validateImportDestination(form))

function resetForm(): void {
  Object.assign(form, defaultForm())
  // Without an import folder, a link is the only way in.
  if (data.value?.settings.import_dir === null) form.mode = 'url'
}

// ---- Polling ----------------------------------------------------------------------------------

// While a job runs (or a job of the wizard has not settled yet) the figures are read again every two seconds;
// an idle server is left alone.
const needPoll = computed(() => running.value !== null || (check.value !== null && checkJob.value === null) || (run.value !== null && runJob.value === null))
let timer: ReturnType<typeof setInterval> | null = null
watch(
  needPoll,
  (on) => {
    if (on && timer === null) timer = setInterval(() => void reload(), 2000)
    if (!on && timer !== null) {
      clearInterval(timer)
      timer = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (timer !== null) clearInterval(timer)
})

// A job of the wizard that left the running state is read once more, for its full report.
const settling = new Set<string>()
function settle(t: Tracked | null, current: ImportJob | null, set: (j: ImportJob) => void): void {
  if (t === null || current !== null || settling.has(t.id)) return
  const listed = data.value?.jobs.find((j) => j.id === t.id)
  if (!listed || listed.status === 'running' || data.value?.running?.job_id === t.id) return
  settling.add(t.id)
  getImport(t.id)
    .then(set)
    .catch(() => set(listed))
    .finally(() => settling.delete(t.id))
}
watch([data, check, run, checkJob, runJob], () => {
  settle(check.value, checkJob.value, (j) => (checkJob.value = j))
  settle(run.value, runJob.value, (j) => (runJob.value = j))
})

function progressOf(t: Tracked | null) {
  return t !== null && data.value?.running?.job_id === t.id ? data.value.running : null
}

// ---- Overview ---------------------------------------------------------------------------------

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

// ---- Wizard -----------------------------------------------------------------------------------

function openWizard(): void {
  resetForm()
  check.value = checkJob.value = run.value = runJob.value = null
  actionError.value = null
  step.value = importSkipPrepare.value ? 2 : 1
  wizard.value = true
}

function closeWizard(): void {
  wizard.value = false
  check.value = checkJob.value = run.value = runJob.value = null
  actionError.value = null
  void reload()
}

const signature = computed(() => JSON.stringify(buildRequest(form, true)))
const checking = computed(() => check.value !== null && checkJob.value === null)
const checkStale = computed(() => check.value !== null && checkJob.value !== null && check.value.sig !== signature.value)
const checkOk = computed(() => checkJob.value !== null && checkJob.value.status === 'done' && !checkStale.value)

async function startCheck(): Promise<void> {
  busy.value = true
  actionError.value = null
  check.value = checkJob.value = null
  try {
    const { id } = await startImport(buildRequest(form, true))
    check.value = { id, sig: signature.value }
    await reload()
  } catch (e) {
    actionError.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function startRun(): Promise<void> {
  busy.value = true
  actionError.value = null
  run.value = runJob.value = null
  try {
    const { id } = await startImport(buildRequest(form, false))
    run.value = { id, sig: '' }
    pushToast('Import started', { kind: 'success' })
    await reload()
  } catch (e) {
    actionError.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function enter(n: number): Promise<void> {
  step.value = n
  actionError.value = null
  if (n === 4) {
    // Come back to a check that still matches the choices instead of reading the source again.
    if (check.value !== null && !checkStale.value && (checkJob.value === null || checkJob.value.status === 'done')) return
    await startCheck()
  } else if (n === 5) {
    await startRun()
  }
}

const nextBlocked = computed(() => {
  if (busy.value) return true
  switch (step.value) {
    case 2:
      return sourceProblem.value !== null
    case 3:
      return sourceProblem.value !== null || destinationProblem.value !== null
    case 4:
      return !checkOk.value
    default:
      return false
  }
})

async function next(): Promise<void> {
  if (nextBlocked.value) return
  await enter(step.value + 1)
}

async function back(): Promise<void> {
  if (step.value === 4 && checking.value) await stop() // a check nobody waits for is not worth the disk reads
  const min = importSkipPrepare.value ? 2 : 1
  step.value = Math.max(min, step.value - 1)
  actionError.value = null
}

async function cancelWizard(): Promise<void> {
  if (step.value === 4 && checking.value) await stop()
  closeWizard()
}

const runFinished = computed(() => runJob.value !== null)
const runActive = computed(() => run.value !== null && runJob.value === null)
// Back is possible until the real import is under way.
const canGoBack = computed(() => step.value > (importSkipPrepare.value ? 2 : 1) && !(step.value === 5 && run.value !== null))
const spaceList = computed(() => spaces.value ?? [])
</script>

<template>
  <section class="view">
    <div class="head">
      <h1>Import</h1>
      <p class="sub">Bring in files from a link, a drive or a folder of the server, or a Google Takeout.</p>
    </div>

    <div class="body">
      <div class="col">
        <div v-if="error" class="alert alert-error" role="alert">
          <Icon name="alert" />
          <span>{{ error }}</span>
          <button type="button" class="btn" @click="reload()">Try again</button>
        </div>
        <p v-else-if="loading && data === null" class="muted" role="status">Loading…</p>

        <template v-if="data && !wizard">
          <SettingsCard v-if="running" :title="running.dry_run ? 'Check in progress' : 'Import in progress'">
            <ImportProgress :progress="running" />
            <div class="btns">
              <button type="button" class="btn" :disabled="busy" @click="stop"><Icon name="x" :size="16" />Cancel</button>
            </div>
            <p v-if="actionError" class="err" role="alert">{{ actionError }}</p>
            <p class="hint">A canceled import keeps what it did and can be resumed from the history.</p>
          </SettingsCard>

          <div class="btns">
            <button type="button" class="btn btn-primary" :disabled="running !== null" @click="openWizard">
              <Icon name="download" :size="16" />New import
            </button>
          </div>
          <p v-if="running" class="hint">An import is under way: a new one can start when it is finished.</p>

          <ImportHistory :jobs="data.jobs" :running="running !== null" @changed="reload()" />
        </template>

        <template v-if="data && wizard">
          <ol class="steps" aria-label="Steps">
            <li v-for="(label, i) in STEPS" :key="label" class="stepi" :class="{ cur: step === i + 1, done: step > i + 1 }" :aria-current="step === i + 1 ? 'step' : undefined">
              <span class="num">
                <Icon v-if="step > i + 1" name="check" :size="14" />
                <template v-else>{{ i + 1 }}</template>
              </span>
              <span class="lbl">{{ label }}</span>
            </li>
          </ol>

          <!-- 1. Help -->
          <SettingsCard v-if="step === 1" title="1. Importing from Google?" description="Optional: how to get your Google Photos and Drive out of Google.">
            <ul class="notes">
              <li>
                Ask Google for your data at <span class="mono">takeout.google.com</span>, choose <em>Google Photos</em> and <em>Drive</em>, and pick .zip archives of 50 GB at most. Download them all: a Takeout comes in numbered parts.
              </li>
              <li>Put the archives in the import folder of this server (or paste a direct download link). They are read where they are, never extracted to disk. e-drive recognizes a Takeout by itself and keeps its dates, places and albums.</li>
              <li>An interrupted import is resumed where it stopped. Nothing is ever deleted at Google, and e-drive never asks for your Google password.</li>
            </ul>
            <label class="radio"><input v-model="importSkipPrepare" type="checkbox" /><span>Skip this step next time</span></label>
          </SettingsCard>

          <!-- 2. Source -->
          <SettingsCard v-else-if="step === 2" title="2. Where are the files?">
            <ImportSourcePicker :form="form" :settings="data.settings" :disabled="false" />
            <p v-if="sourceProblem" class="hint" role="status">{{ sourceProblem }}</p>
          </SettingsCard>

          <!-- 3. Destination -->
          <SettingsCard
            v-else-if="step === 3"
            title="3. Where should it go?"
            description="Pick a folder; the files are copied into it with their folders. Dates, places and albums are kept in e-drive's database; nothing is written next to your files."
          >
            <ImportDestination :form="form" :spaces="spaceList" :disabled="false" :import-writable="data.settings.writable" />
            <p v-if="destinationProblem" class="hint" role="status">{{ destinationProblem }}</p>
          </SettingsCard>

          <!-- 4. Check -->
          <SettingsCard v-else-if="step === 4" title="4. Check" description="Check reads the whole source and writes nothing: it tells you what would be imported, what is already there, and whether there is room.">
            <ImportProgress v-if="busy || checking" :progress="progressOf(check)" />
            <p v-if="actionError" class="err" role="alert">{{ actionError }}</p>
            <template v-if="checkJob">
              <div v-if="checkJob.status !== 'done'" class="alert alert-error" role="alert">
                <Icon name="alert" />
                <span>The check did not finish ({{ checkJob.status }}). {{ checkJob.error ?? '' }}</span>
              </div>
              <ImportReportView v-if="checkJob.report" :report="checkJob.report" />
              <p v-if="checkStale" class="hint" role="status">You changed your choices since this check: run it again before importing.</p>
            </template>
            <div v-if="!busy && !checking" class="btns">
              <button type="button" class="btn" @click="startCheck"><Icon name="refresh" :size="16" />Run again</button>
            </div>
          </SettingsCard>

          <!-- 5. Import -->
          <SettingsCard v-else title="5. Import">
            <template v-if="runActive || busy">
              <ImportProgress :progress="progressOf(run)" />
              <p class="hint">You can close this page: the import continues on the server. Come back to Import in the sidebar to follow it.</p>
            </template>
            <p v-if="actionError" class="err" role="alert">{{ actionError }}</p>
            <template v-if="runJob">
              <div v-if="runJob.status === 'done'" class="alert alert-info" role="status">
                <Icon name="check" />
                <span>The import is finished.</span>
              </div>
              <div v-else class="alert alert-error" role="alert">
                <Icon name="alert" />
                <span>The import did not finish ({{ runJob.status }}). {{ runJob.error ?? '' }} What was done is kept; resume it from the history.</span>
              </div>
              <ImportReportView v-if="runJob.report" :report="runJob.report" />
            </template>
          </SettingsCard>

          <div class="nav">
            <button v-if="!runFinished && !runActive" type="button" class="btn btn-quiet" :disabled="busy && step !== 4" @click="cancelWizard">Cancel</button>
            <button v-if="runActive" type="button" class="btn" :disabled="busy" @click="stop"><Icon name="x" :size="16" />Cancel import</button>
            <span class="spacer" />
            <button v-if="canGoBack && !runFinished" type="button" class="btn" :disabled="busy && step !== 4" @click="back">Back</button>
            <button v-if="step < 4" type="button" class="btn btn-primary" :disabled="nextBlocked" @click="next">Next</button>
            <button v-else-if="step === 4" type="button" class="btn btn-primary" :disabled="nextBlocked" @click="next">
              <Icon name="download" :size="16" />Import
            </button>
            <button v-else-if="runFinished" type="button" class="btn btn-primary" @click="closeWizard">Done</button>
            <button v-else-if="!runActive && !busy" type="button" class="btn btn-primary" @click="startRun">Try again</button>
          </div>
        </template>
      </div>
    </div>
  </section>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}
.head {
  padding: 20px 24px 12px;
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.sub {
  margin: 2px 0 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.body {
  flex: 1;
  padding: 0 24px 24px;
  overflow: auto;
}
.col {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 820px;
}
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
  overflow-wrap: anywhere;
}
.btns {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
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
.steps {
  display: flex;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.stepi {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  min-width: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.num {
  display: grid;
  flex: none;
  place-items: center;
  width: 24px;
  height: 24px;
  border: 1px solid var(--color-border);
  border-radius: 50%;
  font-size: 12px;
  font-weight: 700;
}
.stepi.cur {
  color: var(--color-text);
  font-weight: 600;
}
.stepi.cur .num {
  border-color: var(--color-accent);
  background: var(--color-accent);
  color: #fff;
}
.stepi.done .num {
  border-color: var(--color-accent);
  color: var(--color-accent-text);
}
.lbl {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.nav {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.spacer {
  flex: 1;
}
@media (max-width: 640px) {
  .head {
    padding: 16px 16px 10px;
  }
  .body {
    padding: 0 16px 20px;
  }
  .stepi:not(.cur) .lbl {
    display: none;
  }
  .stepi.cur {
    flex: 3;
  }
}
</style>
