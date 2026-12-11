<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { describeError } from '../api/client'
import { deletePeerGrant, listPeerGrants, revokePeerGrant, type PeerGrant } from '../api/federation'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/federation'
import { canRemoveGrant, canRevoke, grantStateLabels, roleLabel } from '../lib/federation'
import { formatDate, formatDateTime } from '../lib/format'
import ConfirmDialog from './ConfirmDialog.vue'
import FileIcon from './FileIcon.vue'
import Icon from './Icon.vue'

// The shares that other e-drives added from the links of the owner: state (active, inactive, removed by the
// recipient, revoked, expired), last use, and the actions that make sense for each state.
const grants = shallowRef<PeerGrant[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const revoking = ref<PeerGrant | null>(null)
const ctrl = new AbortController()

async function load(): Promise<void> {
  try {
    grants.value = (await listPeerGrants(ctrl.signal)).items
    error.value = null
  } catch (e) {
    if (ctrl.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!ctrl.signal.aborted) loading.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => ctrl.abort())

async function revoke(g: PeerGrant): Promise<void> {
  await revokePeerGrant(g.id)
  pushToast(t('fed.grants.revoked'))
  await load()
}

async function remove(g: PeerGrant): Promise<void> {
  try {
    await deletePeerGrant(g.id)
    pushToast(t('fed.grants.removed'))
    await load()
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}
</script>

<template>
  <section class="grants" aria-labelledby="grants-title">
    <header>
      <h2 id="grants-title">{{ t('fed.grants.title') }}</h2>
      <p class="sub">{{ t('fed.grants.subtitle') }}</p>
    </header>
    <p v-if="error" class="alert alert-error" role="alert">{{ error }}</p>
    <p v-else-if="loading" class="muted" role="status">{{ t('fed.grants.loading') }}</p>
    <p v-else-if="grants.length === 0" class="muted">{{ t('fed.grants.empty') }}</p>
    <ul v-else class="list" :aria-label="t('fed.grants.title')">
      <li v-for="g in grants" :key="g.id" class="row" :class="`st-${g.state}`">
        <FileIcon :name="g.name" :folder="g.kind === 'folder'" size="sm" />
        <div class="info">
          <span class="name" :title="g.name">{{ g.name }}</span>
          <span class="meta">{{ g.path || t('fed.grants.gone') }}</span>
        </div>
        <div class="facts">
          <span class="badge" :class="`b-${g.state}`">{{ grantStateLabels[g.state] }}</span>
          <span class="meta">{{ t('fed.grants.by', { peer: g.peer_name, when: formatDate(g.created_at) }) }} · {{ roleLabel(g.role) }}</span>
          <span class="meta">{{ g.last_seen_at ? t('fed.grants.lastSeen', { when: formatDateTime(g.last_seen_at) }) : t('fed.grants.neverSeen') }}</span>
          <span v-if="g.state === 'inactive'" class="meta warn">{{ t('fed.grants.inactiveHint') }}</span>
        </div>
        <div class="actions">
          <button v-if="canRevoke(g)" type="button" class="icon-btn danger" :aria-label="t('fed.grants.revokeAria', { name: g.name, peer: g.peer_name })" :title="t('fed.grants.revoke')" @click="revoking = g">
            <Icon name="x" :size="18" />
          </button>
          <button v-if="canRemoveGrant(g)" type="button" class="icon-btn" :aria-label="t('fed.grants.removeAria', { name: g.name, peer: g.peer_name })" :title="t('fed.grants.remove')" @click="remove(g)">
            <Icon name="trash" :size="18" />
          </button>
        </div>
      </li>
    </ul>
    <ConfirmDialog v-if="revoking" :title="t('fed.grants.revokeTitle')" :confirm="t('fed.grants.revoke')" :action="() => revoke(revoking as PeerGrant)" @close="revoking = null">
      <p class="msg">{{ t('fed.grants.revokeMessage', { peer: revoking.peer_name, name: revoking.name }) }}</p>
    </ConfirmDialog>
  </section>
</template>

<style scoped>
.grants {
  padding: 8px 24px 24px;
}
h2 {
  font-family: var(--font-display);
  font-size: 20px;
  font-weight: 600;
}
.sub,
.muted {
  margin: 2px 0 12px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.list {
  margin: 0;
  padding: 0;
  list-style: none;
}
.row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) minmax(0, 320px) auto;
  align-items: center;
  gap: 16px;
  min-height: 64px;
  padding: 8px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.row.st-revoked,
.row.st-expired,
.row.st-released {
  opacity: 0.7;
}
.info,
.facts {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meta {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.warn {
  color: var(--color-warn-text);
}
.badge {
  align-self: flex-start;
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  background: var(--color-hover);
  font-size: 11px;
  font-weight: 600;
}
.b-active {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
}
.b-inactive {
  color: var(--color-warn-text);
}
.actions {
  display: flex;
  align-items: center;
  gap: 4px;
}
.danger {
  color: var(--color-danger);
}
.msg {
  margin: 0;
  font-size: 14px;
  line-height: 1.5;
}
@media (max-width: 900px) {
  .row {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }
  .facts {
    display: none;
  }
}
</style>
