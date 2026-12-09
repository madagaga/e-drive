<script setup lang="ts">
import { computed, ref } from 'vue'
import { cancelBackup, runBackup, type BackupOverview } from '../../api/backup'
import { describeError } from '../../api/client'
import { durationText, progressText, runOutcome, snapshotLabel } from '../../lib/backup'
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
  <SettingsCard title="Backup status">
    <div v-if="progress" class="progress" role="status" aria-live="polite">
      <div class="line">
        <Icon name="refresh" :size="16" />
        <span>{{ progress.kind === 'db' ? 'Copying the databases' : 'Backing up' }}: {{ progressText(progress) }}</span>
      </div>
      <div class="bar" aria-hidden="true"><span /></div>
    </div>

    <dl class="facts">
      <dt>Last backup</dt>
      <dd>
        <template v-if="run">
          <span class="tone" :class="outcome.tone">{{ outcome.text }}</span>
          {{ formatDateTime(run.finished_at) }}
          <span class="muted">({{ durationText(run.started_at, run.finished_at) }}<template v-if="run.result === 'ok'">, {{ formatSize(run.bytes) }} transferred</template>)</span>
        </template>
        <template v-else>Never run</template>
      </dd>
      <template v-if="run?.snapshot">
        <dt>Latest snapshot</dt>
        <dd>{{ snapshotLabel(run.snapshot) }}</dd>
      </template>
      <dt>Next backup</dt>
      <dd>
        <template v-if="overview.next_run">{{ formatDateTime(overview.next_run) }}</template>
        <template v-else>Off</template>
      </dd>
    </dl>
    <p v-if="run?.error" class="detail" :class="outcome.tone">{{ run.error }}</p>
    <p v-if="error" class="detail bad" role="alert">{{ error }}</p>

    <div class="btns">
      <button v-if="!progress" type="button" class="btn btn-primary" :disabled="busy || !enabled" @click="act(runBackup)">
        <Icon name="upload" :size="16" />Back up now
      </button>
      <button v-else type="button" class="btn" :disabled="busy" @click="act(cancelBackup)"><Icon name="x" :size="16" />Cancel</button>
    </div>
    <p v-if="!enabled && !progress" class="muted">Turn the backup on above to run it.</p>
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
