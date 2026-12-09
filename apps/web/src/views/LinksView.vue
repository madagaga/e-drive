<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { describeError } from '../api/client'
import { listLinks, revokeLink, rotateLink } from '../api/links'
import type { ShareLink } from '../api/types'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import EditLinkDialog from '../components/EditLinkDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import AppDialog from '../components/AppDialog.vue'
import { pushToast } from '../composables/useToasts'
import { formatDate, formatDateTime } from '../lib/format'
import { downloadsLabel, isEditable, statusLabels } from '../lib/links'
import { driveUrl } from '../router/routes'
import { onLinkClick } from '../router/useRoute'

const links = shallowRef<ShareLink[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const editing = ref<ShareLink | null>(null)
const revoking = ref<ShareLink | null>(null)
const replacing = ref<ShareLink | null>(null)
const fresh = ref<ShareLink | null>(null)
const ctrl = new AbortController()

async function load(): Promise<void> {
  loading.value = true
  try {
    links.value = (await listLinks(ctrl.signal)).items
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

function replace(l: ShareLink): void {
  links.value = links.value.map((x) => (x.id === l.id ? l : x))
}

async function revoke(l: ShareLink): Promise<void> {
  await revokeLink(l.id)
  pushToast('Link revoked')
  await load()
}

async function newAddress(l: ShareLink): Promise<void> {
  fresh.value = await rotateLink(l.id)
  await load()
}

async function copyFresh(): Promise<void> {
  const url = fresh.value?.url
  if (!url) return
  try {
    await navigator.clipboard.writeText(url)
    pushToast('Link copied', { kind: 'success' })
  } catch {
    ;(document.getElementById('fresh-url') as HTMLInputElement | null)?.select()
  }
}

function folderOf(l: ShareLink): string {
  const i = l.path.lastIndexOf('/')
  return i <= 0 ? '/' : l.path.slice(0, i)
}
</script>

<template>
  <section class="view">
    <header class="head">
      <h1>Shared links</h1>
      <p class="sub">Public links to your files and folders. Anyone who has the address can open them until they expire.</p>
    </header>

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load">Try again</button>
    </div>
    <div v-else-if="loading && links.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>Loading…</p>
    </div>
    <div v-else-if="links.length === 0" class="state">
      <Icon name="link" :size="40" />
      <p class="big">No shared links yet</p>
      <p>Right-click a file or folder and choose “Share link…”.</p>
    </div>
    <ul v-else class="list" aria-label="Shared links">
      <li v-for="l in links" :key="l.id" class="row" :class="`st-${l.status}`">
        <FileIcon :name="l.name" :folder="l.kind === 'folder'" size="sm" />
        <div class="info">
          <span class="name" :title="l.name">{{ l.name }}</span>
          <a
            v-if="l.path"
            class="meta where"
            :href="driveUrl(l.space_id, folderOf(l))"
            :title="l.path"
            @click="onLinkClick($event, driveUrl(l.space_id, folderOf(l)))"
            >{{ l.path }}</a
          >
          <span v-else class="meta">The item is no longer in the drive</span>
        </div>
        <div class="facts">
          <span class="badge" :class="`b-${l.status}`">{{ statusLabels[l.status] }}</span>
          <span class="meta">Created {{ formatDate(l.created_at) }} · expires {{ formatDate(l.expires_at) }}</span>
          <span class="meta">
            {{ downloadsLabel(l) }}<template v-if="l.last_access_at"> · last opened {{ formatDateTime(l.last_access_at) }}</template
            ><template v-else> · never opened</template>
          </span>
          <span class="meta flags">
            <template v-if="l.has_password"><Icon name="lock" :size="12" /> Password</template>
            <template v-if="!l.allow_download"> · View only</template>
          </span>
        </div>
        <div class="actions">
          <button type="button" class="icon-btn" :aria-label="`Edit the link to ${l.name}`" title="Edit" :disabled="!isEditable(l)" @click="editing = l">
            <Icon name="pencil" :size="18" />
          </button>
          <button type="button" class="icon-btn" :aria-label="`Replace the address of the link to ${l.name}`" title="New address" :disabled="!isEditable(l)" @click="replacing = l">
            <Icon name="refresh" :size="18" />
          </button>
          <button type="button" class="icon-btn danger" :aria-label="`Revoke the link to ${l.name}`" title="Revoke" :disabled="!isEditable(l)" @click="revoking = l">
            <Icon name="trash" :size="18" />
          </button>
        </div>
      </li>
    </ul>

    <EditLinkDialog v-if="editing" :key="editing.id" :link="editing" @saved="replace" @close="editing = null" />
    <ConfirmDialog v-if="revoking" title="Revoke this link?" confirm="Revoke" :action="() => revoke(revoking as ShareLink)" @close="revoking = null">
      <p class="msg">Nobody will be able to open “{{ revoking.name }}” with this link any more. This cannot be undone.</p>
    </ConfirmDialog>
    <ConfirmDialog v-if="replacing" title="Replace the address?" confirm="Replace" :action="() => newAddress(replacing as ShareLink)" @close="replacing = null">
      <p class="msg">The current address stops working at once. You will get a new one to send.</p>
    </ConfirmDialog>
    <AppDialog v-if="fresh" title="New address" @close="fresh = null">
      <p class="msg">This address is shown only now. Copy it before closing.</p>
      <div class="urlrow">
        <input id="fresh-url" class="input" type="text" readonly :value="fresh.url" aria-label="Link address" @focus="($event.target as HTMLInputElement).select()" />
        <button type="button" class="btn btn-primary" @click="copyFresh"><Icon name="copy" :size="16" />Copy</button>
      </div>
      <template #footer>
        <button type="button" class="btn" @click="fresh = null">Done</button>
      </template>
    </AppDialog>
  </section>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: auto;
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
.list {
  margin: 0;
  padding: 0 24px 24px;
  list-style: none;
}
.row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) minmax(0, 300px) auto;
  align-items: center;
  gap: 16px;
  min-height: 64px;
  padding: 8px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.row.st-revoked,
.row.st-expired {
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
.where {
  text-decoration: none;
}
.where:hover {
  color: var(--color-text);
  text-decoration: underline;
}
.flags {
  display: flex;
  align-items: center;
  gap: 4px;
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
.b-broken,
.b-exhausted {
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
.state {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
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
.msg {
  margin: 0;
  font-size: 14px;
  line-height: 1.5;
}
.urlrow {
  display: flex;
  gap: 8px;
}
.urlrow .input {
  flex: 1;
  min-width: 0;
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
