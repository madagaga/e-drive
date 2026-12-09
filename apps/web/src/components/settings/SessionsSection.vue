<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { listAccountSessions, revokeAccountSession, revokeOtherSessions } from '../../api/account'
import { describeError } from '../../api/client'
import type { AccountSession } from '../../api/types'
import { pushToast } from '../../composables/useToasts'
import { formatDateTime } from '../../lib/format'
import { relativeTime } from '../../lib/inbox'
import { isMobileUserAgent } from '../../lib/settings'
import { summarizeUserAgent } from '../../lib/userAgent'
import ConfirmDialog from '../ConfirmDialog.vue'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

// Bumped by the parent when something changed the sessions elsewhere (password change).
const props = defineProps<{ refreshKey: number }>()

const sessions = ref<AccountSession[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const busyId = ref<string | null>(null)
const confirmingAll = ref(false)
let ctrl: AbortController | null = null

const others = computed(() => sessions.value.filter((s) => !s.current))

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  try {
    const list = await listAccountSessions(mine.signal)
    if (mine.signal.aborted) return
    sessions.value = list
    error.value = null
  } catch (e) {
    if (!mine.signal.aborted) error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void load()
watch(() => props.refreshKey, () => void load())
onBeforeUnmount(() => ctrl?.abort())

function title(s: AccountSession): string {
  const t = summarizeUserAgent(s.user_agent)
  return t === 'Unknown device' && s.label ? s.label : t
}

async function revoke(s: AccountSession): Promise<void> {
  if (busyId.value) return
  busyId.value = s.id
  try {
    await revokeAccountSession(s.id)
    sessions.value = sessions.value.filter((x) => x.id !== s.id)
    pushToast('Session signed out', { kind: 'success' })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
    void load()
  } finally {
    busyId.value = null
  }
}

async function revokeAll(): Promise<void> {
  const res = await revokeOtherSessions()
  const n = res.revoked_sessions
  pushToast(n === 0 ? 'No other sessions to sign out' : `${n} ${n === 1 ? 'session' : 'sessions'} signed out`, {
    kind: 'success',
  })
  await load()
}
</script>

<template>
  <SettingsCard
    title="Sessions"
    description="Browsers and apps currently signed in. A session ends after 30 days without use, or 90 days after sign-in."
  >
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
    </div>
    <p v-if="loading" class="muted" role="status">Loading…</p>
    <ul v-else class="list" aria-label="Active sessions">
      <li v-for="s in sessions" :key="s.id" class="row">
        <span class="device" aria-hidden="true"><Icon :name="isMobileUserAgent(s.user_agent) ? 'smartphone' : 'monitor'" :size="20" /></span>
        <div class="info">
          <div class="name">
            <span>{{ title(s) }}</span>
            <span v-if="s.current" class="badge">This device</span>
          </div>
          <div class="meta">
            <span v-if="s.ip">{{ s.ip }}</span>
            <span :title="formatDateTime(s.last_seen_at)">Active {{ relativeTime(s.last_seen_at) }}</span>
            <span>Signed in {{ formatDateTime(s.created_at) }}</span>
          </div>
        </div>
        <button v-if="!s.current" type="button" class="btn" :disabled="busyId !== null" @click="revoke(s)">
          {{ busyId === s.id ? 'Signing out…' : 'Sign out' }}
        </button>
      </li>
    </ul>
    <div class="actions">
      <button type="button" class="btn" :disabled="others.length === 0" @click="confirmingAll = true">
        Sign out all other sessions
      </button>
    </div>

    <ConfirmDialog
      v-if="confirmingAll"
      title="Sign out all other sessions?"
      confirm="Sign out others"
      :action="revokeAll"
      @close="confirmingAll = false"
    >
      <p>
        {{ others.length }} {{ others.length === 1 ? 'session' : 'sessions' }} will be signed out. This device stays
        signed in.
      </p>
    </ConfirmDialog>
  </SettingsCard>
</template>

<style scoped>
.list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.row:last-child {
  border-bottom: none;
}
.device {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: var(--color-surface-2);
  color: var(--color-text-muted);
}
.info {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.name {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
}
.badge {
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--color-accent-soft, var(--color-surface-3));
  color: var(--color-accent);
  font-size: 11px;
  font-weight: 600;
}
.meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  font-size: 12px;
  color: var(--color-text-muted);
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.actions {
  display: flex;
}
</style>
