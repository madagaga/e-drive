<script setup lang="ts">
import { ref } from 'vue'
import { deleteImport, getImport, importReportUrl, resumeImport, type ImportJob } from '../../api/imports'
import { describeError } from '../../api/client'
import { formatDateTime } from '../../lib/format'
import { canResume, jobKind, statusView } from '../../lib/imports'
import Icon from '../Icon.vue'
import ImportReportView from './ImportReportView.vue'
import SettingsCard from './SettingsCard.vue'

const props = defineProps<{ jobs: ImportJob[]; running: boolean }>()
const emit = defineEmits<{ changed: []; reuse: [job: ImportJob] }>()

const open = ref<string | null>(null)
const full = ref<ImportJob | null>(null)
const busy = ref(false)
const error = ref<string | null>(null)

async function toggle(j: ImportJob): Promise<void> {
  if (open.value === j.id) {
    open.value = null
    full.value = null
    return
  }
  open.value = j.id
  full.value = j
  try {
    const f = await getImport(j.id) // with the list of the entries that failed
    if (open.value === j.id) full.value = f
  } catch (e) {
    error.value = describeError(e)
  }
}

async function act(fn: () => Promise<unknown>): Promise<void> {
  busy.value = true
  error.value = null
  try {
    await fn()
    emit('changed')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

function summary(j: ImportJob): string {
  const r = j.report
  if (!r) return j.error ?? ''
  const verb = j.dry_run ? 'would import' : 'imported'
  return `${r.imported.toLocaleString('en-US')} files ${verb}${r.duplicates ? `, ${r.duplicates.toLocaleString('en-US')} already there` : ''}${r.errors ? `, ${r.errors} errors` : ''}`
}

void props
</script>

<template>
  <SettingsCard v-if="jobs.length" title="History" description="The last imports and simulations, with their reports.">
    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <ul class="jobs">
      <li v-for="j in jobs" :key="j.id" class="job">
        <button type="button" class="head" :aria-expanded="open === j.id" @click="toggle(j)">
          <span class="kind">{{ jobKind(j) }}</span>
          <span class="tone" :class="statusView(j).tone">{{ statusView(j).text }}</span>
          <span class="when">{{ formatDateTime(j.started_at) }}</span>
          <span class="sum">{{ summary(j) }}</span>
        </button>
        <div v-if="open === j.id && full" class="body">
          <p v-if="full.error" class="err">{{ full.error }}</p>
          <ImportReportView v-if="full.report" :report="full.report" />
          <p v-else-if="full.status !== 'running'" class="muted">No report: the job did not get as far as reading the archives.</p>
          <div class="btns">
            <button v-if="canResume(full)" type="button" class="btn btn-primary" :disabled="busy || running" @click="act(() => resumeImport(full!.id))">
              <Icon name="play" :size="16" />Resume
            </button>
            <button v-if="full.dry_run && full.status === 'done'" type="button" class="btn btn-primary" :disabled="busy || running" @click="emit('reuse', full)">
              <Icon name="download" :size="16" />Import for real
            </button>
            <a v-if="full.report" class="btn" :href="importReportUrl(full.id)" download><Icon name="download" :size="16" />Download the report</a>
            <button v-if="full.status !== 'running'" type="button" class="btn btn-quiet" :disabled="busy" @click="act(() => deleteImport(full!.id))">
              <Icon name="trash" :size="16" />Remove from the history
            </button>
          </div>
        </div>
      </li>
    </ul>
  </SettingsCard>
</template>

<style scoped>
.jobs {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius);
}
.job + .job {
  border-top: 1px solid var(--color-border-subtle);
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 12px;
  width: 100%;
  padding: 10px 12px;
  border: none;
  background: none;
  color: var(--color-text);
  font: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.head:hover {
  background: var(--color-hover);
}
.kind {
  font-weight: 700;
}
.tone.ok {
  color: var(--color-ok-text);
}
.tone.warn {
  color: var(--color-warn-text);
}
.tone.bad {
  color: var(--color-danger-text);
}
.tone.run {
  color: var(--color-accent-text);
}
.when,
.sum,
.muted {
  color: var(--color-text-muted);
  font-size: 12px;
}
.body {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 4px 12px 14px;
}
.muted {
  margin: 0;
}
.err {
  margin: 0;
  color: var(--color-danger-text);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.btns {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
