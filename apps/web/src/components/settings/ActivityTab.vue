<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { describeError } from '../../api/client'
import { listAudit, type AuditQuery } from '../../api/links'
import type { AuditEvent } from '../../api/types'
import { t } from '../../i18n/settings'
import Icon from '../Icon.vue'
import TabHeader from './TabHeader.vue'
import { formatDateTime } from '../../lib/format'
import { ACTION_GROUPS, actionLabel, actorLabel, endOfDay, eventSubject, startOfDay } from '../../lib/links'

// Activity tab: the audit log of the instance (sign-ins, link accesses, deletions, settings), newest first.
const PAGE = 50

const group = ref('all')
const from = ref('')
const to = ref('')
const events = shallowRef<AuditEvent[]>([])
const next = ref<number | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)
let ctrl: AbortController | null = null

function query(before?: number): AuditQuery {
  const q: AuditQuery = { limit: PAGE }
  const action = ACTION_GROUPS.find((g) => g.id === group.value)?.action
  if (action) q.action = action
  const s = from.value ? startOfDay(from.value) : null
  const u = to.value ? endOfDay(to.value) : null
  if (s) q.since = s
  if (u) q.until = u
  if (before) q.before = before
  return q
}

async function load(more = false): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const page = await listAudit(query(more ? (next.value ?? undefined) : undefined), mine.signal)
    if (mine.signal.aborted) return
    events.value = more ? [...events.value, ...page.items] : page.items
    next.value = page.next_before
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

onMounted(() => void load())
onBeforeUnmount(() => ctrl?.abort())
</script>

<template>
  <TabHeader :title="t('tab.activity.label')" :description="t('tab.activity.description')" />
  <div class="activity">

    <form class="filters" @submit.prevent="load()">
      <div class="field">
        <label for="act-type">{{ t('activity.type') }}</label>
        <select id="act-type" v-model="group" class="input" @change="load()">
          <option v-for="g in ACTION_GROUPS" :key="g.id" :value="g.id">{{ g.label }}</option>
        </select>
      </div>
      <div class="field">
        <label for="act-from">{{ t('activity.from') }}</label>
        <input id="act-from" v-model="from" class="input" type="date" @change="load()" />
      </div>
      <div class="field">
        <label for="act-to">{{ t('activity.to') }}</label>
        <input id="act-to" v-model="to" class="input" type="date" @change="load()" />
      </div>
      <button type="button" class="btn" :disabled="loading" @click="load()"><Icon name="refresh" :size="16" />{{ t('common.refresh') }}</button>
    </form>

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load()">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && events.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('common.loading') }}</p>
    </div>
    <div v-else-if="events.length === 0" class="state">
      <Icon name="clock" :size="40" />
      <p class="big">{{ t('activity.empty') }}</p>
    </div>
    <template v-else>
      <div class="table-wrap">
      <table class="log" :aria-label="t('activity.tableAria')">
        <thead>
          <tr>
            <th scope="col">{{ t('activity.colWhen') }}</th>
            <th scope="col">{{ t('activity.colEvent') }}</th>
            <th scope="col">{{ t('activity.colWho') }}</th>
            <th scope="col">{{ t('activity.colConcerns') }}</th>
            <th scope="col">{{ t('activity.colFrom') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="e in events" :key="e.id" :class="{ bad: e.result !== 'ok' }">
            <td class="when">{{ formatDateTime(e.at) }}</td>
            <td>
              {{ actionLabel(e.action) }}
              <span v-if="e.result !== 'ok'" class="res">{{ e.result === 'denied' ? t('activity.refused') : t('activity.failed') }}</span>
            </td>
            <td>{{ actorLabel(e.actor) }}</td>
            <td class="subject" :title="eventSubject(e)">{{ eventSubject(e) }}</td>
            <td class="ip">{{ e.ip }}</td>
          </tr>
        </tbody>
      </table>
      </div>
      <div v-if="next !== null" class="more">
        <button type="button" class="btn" :disabled="loading" @click="load(true)">{{ loading ? t('common.loading') : t('activity.loadMore') }}</button>
      </div>
    </template>
  </div>
</template>

<style scoped>
.activity {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.filters {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 12px;
}
.filters .field {
  flex: 1;
  min-width: 140px;
}
.filters .input {
  height: 40px;
  font-size: 14px;
}
.table-wrap {
  overflow-x: auto;
}
.log {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
th {
  padding: 6px 8px;
  border-bottom: 1px solid var(--color-border);
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 600;
  text-align: left;
  white-space: nowrap;
}
td {
  padding: 8px;
  border-bottom: 1px solid var(--color-border-subtle);
  vertical-align: top;
}
.when,
.ip {
  color: var(--color-text-muted);
  white-space: nowrap;
}
.subject {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.res {
  margin-left: 6px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  background: var(--color-hover);
  color: var(--color-warn-text);
  font-size: 11px;
  font-weight: 600;
}
.more {
  display: flex;
  justify-content: center;
  padding: 8px 0;
}
.state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 32px 24px;
  color: var(--color-text-muted);
  text-align: center;
}
.state p {
  margin: 0;
}
.state .big {
  color: var(--color-text);
  font-size: 16px;
  font-weight: 600;
}
</style>
