<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { describeError } from '../../api/client'
import { putBackupConfig, runDatabaseCopy, type BackupOverview } from '../../api/backup'
import { pushToast } from '../../composables/useToasts'
import { t } from '../../i18n/backup'
import { BOUNDS, runOutcome } from '../../lib/backup'
import { backupRunNote } from '../../lib/serverReasons'
import { formatDateTime, formatSize } from '../../lib/format'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

const props = defineProps<{ overview: BackupOverview }>()
const emit = defineEmits<{ update: [o: BackupOverview]; changed: [] }>()

const db = computed(() => props.overview.databases)
const copying = computed(() => props.overview.running !== null)
const outcome = computed(() => runOutcome(db.value.last_run))

const keep = ref(String(props.overview.config.db_copies))
const busy = ref(false)
const error = ref<string | null>(null)

watch(() => props.overview.config.db_copies, (n) => (keep.value = String(n)))

const keepValue = computed(() => (/^\d+$/.test(keep.value.trim()) ? Number(keep.value) : NaN))
const keepDirty = computed(() => keepValue.value !== props.overview.config.db_copies)
const keepError = computed(() =>
  Number.isInteger(keepValue.value) && keepValue.value >= BOUNDS.db_copies.min && keepValue.value <= BOUNDS.db_copies.max
    ? null
    : t('databases.keepError', BOUNDS.db_copies),
)

async function copyNow(): Promise<void> {
  busy.value = true
  error.value = null
  try {
    await runDatabaseCopy()
    emit('changed')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function saveKeep(): Promise<void> {
  if (keepError.value) return
  busy.value = true
  error.value = null
  try {
    emit('update', await putBackupConfig({ db_copies: keepValue.value }))
    pushToast(t('databases.saved'), { kind: 'success' })
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <SettingsCard
    :title="t('databases.title')"
    :description="t('databases.description')"
  >
    <dl class="facts">
      <dt>{{ t('databases.lastCopy') }}</dt>
      <dd>
        <template v-if="db.last_at">{{ formatDateTime(db.last_at) }}</template>
        <template v-else>{{ t('databases.none') }}</template>
        <span v-if="db.last_run && outcome.tone !== 'ok'" class="tone" :class="outcome.tone">{{ outcome.text }}</span>
      </dd>
      <dt>{{ t('databases.kept') }}</dt>
      <dd>{{ db.count }} ({{ formatSize(db.size) }})</dd>
      <dt>{{ t('databases.next') }}</dt>
      <dd>{{ formatDateTime(db.next_at) }}</dd>
    </dl>
    <p v-if="db.last_run?.error" class="warn">{{ backupRunNote(db.last_run) }}</p>

    <form class="keep" novalidate @submit.prevent="saveKeep">
      <label for="db-copies">{{ t('databases.keepLabel') }}</label>
      <input id="db-copies" v-model="keep" class="input num" type="text" inputmode="numeric" :disabled="busy" />
      <span>{{ t('databases.keepUnit') }}</span>
      <button v-if="keepDirty" type="submit" class="btn btn-primary" :disabled="busy || keepError !== null">{{ t('databases.save') }}</button>
    </form>
    <p v-if="keepDirty && keepError" class="err" role="alert">{{ keepError }}</p>
    <p v-if="error" class="err" role="alert">{{ error }}</p>

    <div class="actions">
      <button type="button" class="btn" :disabled="busy || copying" @click="copyNow">
        <Icon name="copy" :size="16" />{{ copying && overview.running?.kind === 'db' ? t('databases.copying') : t('databases.copyNow') }}
      </button>
    </div>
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
.tone {
  margin-left: 8px;
  font-weight: 600;
}
.tone.warn {
  color: var(--color-warn-text);
}
.tone.bad {
  color: var(--color-danger-text);
}
.warn {
  margin: 0;
  color: var(--color-warn-text);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.keep {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.num {
  width: 64px;
  height: 36px;
  text-align: right;
}
.err {
  margin: 0;
  color: var(--color-danger-text);
  font-size: 12px;
}
.actions {
  display: flex;
}
</style>
