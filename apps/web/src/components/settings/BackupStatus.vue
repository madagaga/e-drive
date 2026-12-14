<script setup lang="ts">
import { computed, ref } from 'vue'
import { cancelBackup, runBackup, type BackupOverview } from '../../api/backup'
import { describeError } from '../../api/client'
import { durationText, progressText, runOutcome, snapshotLabel } from '../../lib/backup'
import { backupRunNote } from '../../lib/serverReasons'
import { t } from '../../i18n/backup'
import { formatDateTime, formatSize } from '../../lib/format'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

const props = defineProps<{ overview: BackupOverview }>()
const emit = defineEmits<{ changed: [] }>()

const busy = ref(false)
const error = ref<string | null>(null)

const run = computed(() => props.overview.last_run)
const outcome = computed(() => runOutcome(run.value))
const progress = computed(() => props.overview.running)
const enabled = computed(() => props.overview.config.enabled)

/** "(2 min 5 s, 1.2 GB transferred)": the size is only known for a run that succeeded. */
function runDetail(r: NonNullable<typeof run.value>): string {
  const duration = durationText(r.started_at, r.finished_at)
  return r.result === 'ok' ? t('status.durationTransferred', { duration, size: formatSize(r.bytes) }) : t('status.duration', { duration })
}

async function act(fn: () => Promise<void>): Promise<void> {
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
</script>

<template>
  <SettingsCard :title="t('status.title')">
    <div v-if="progress" class="progress" role="status" aria-live="polite">
      <div class="line">
        <Icon name="refresh" :size="16" />
        <span>{{ t(progress.kind === 'db' ? 'status.progressDb' : 'status.progressBackup', { progress: progressText(progress) }) }}</span>
      </div>
      <div class="bar" aria-hidden="true"><span /></div>
    </div>

    <dl class="facts">
      <dt>{{ t('status.lastBackup') }}</dt>
      <dd>
        <template v-if="run">
          <span class="tone" :class="outcome.tone">{{ outcome.text }}</span>
          {{ formatDateTime(run.finished_at) }}
          <span class="muted">{{ runDetail(run) }}</span>
        </template>
        <template v-else>{{ t('outcome.never') }}</template>
      </dd>
      <template v-if="run?.snapshot">
        <dt>{{ t('status.latestSnapshot') }}</dt>
        <dd>{{ snapshotLabel(run.snapshot) }}</dd>
      </template>
      <dt>{{ t('status.next') }}</dt>
      <dd>
        <template v-if="overview.next_run">{{ formatDateTime(overview.next_run) }}</template>
        <template v-else>{{ t('status.off') }}</template>
      </dd>
    </dl>
    <p v-if="run?.error" class="detail" :class="outcome.tone">{{ backupRunNote(run) }}</p>
    <p v-if="error" class="detail bad" role="alert">{{ error }}</p>

    <div class="btns">
      <button v-if="!progress" type="button" class="btn btn-primary" :disabled="busy || !enabled" @click="act(runBackup)">
        <Icon name="upload" :size="16" />{{ t('status.backUpNow') }}
      </button>
      <button v-else type="button" class="btn" :disabled="busy" @click="act(cancelBackup)"><Icon name="x" :size="16" />{{ t('status.cancel') }}</button>
    </div>
    <p v-if="!enabled && !progress" class="muted">{{ t('status.turnOnHint') }}</p>
  </SettingsCard>
</template>

<style scoped>
.facts {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 6px 16px;
  margin: 0;
  font-size: 13px;
}
dt {
  color: var(--color-text-muted);
}
dd {
  margin: 0;
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
}
.tone {
  margin-right: 6px;
  font-weight: 600;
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
.detail {
  margin: 0;
  font-size: 12px;
  overflow-wrap: anywhere;
}
.detail.warn {
  color: var(--color-warn-text);
}
.detail.bad {
  color: var(--color-danger-text);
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
  width: 35%;
  height: 100%;
  border-radius: 2px;
  background: currentColor;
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
  .bar span {
    animation: none;
  }
}
.btns {
  display: flex;
  gap: 8px;
}
</style>
