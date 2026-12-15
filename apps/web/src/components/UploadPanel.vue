<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  cancelAll,
  cancelUpload,
  clearFinished,
  pauseUpload,
  resumeUpload,
  useUploads,
  type UploadItem,
} from '../composables/useUploads'
import { t } from '../i18n/dialogs'
import { formatSize } from '../lib/format'
import { uploadErrorText } from '../lib/uploadErrors'
import Icon from './Icon.vue'

const { items, active } = useUploads()
const collapsed = ref(false)

const finished = computed(() => items.filter((i) => i.status === 'done' || i.status === 'canceled').length)
const title = computed(() => {
  if (active.value > 0) return t('uploads.uploading', { count: active.value })
  const failed = items.filter((i) => i.status === 'error').length
  if (failed > 0) return t('uploads.failedCount', { count: failed })
  return t('uploads.title')
})

function statusText(it: UploadItem): string {
  switch (it.status) {
    case 'queued':
      return t('uploads.waiting')
    case 'uploading':
      return t('uploads.progress', { loaded: formatSize(it.loaded), size: formatSize(it.size) })
    case 'paused':
      return t('uploads.pausedAt', { loaded: formatSize(it.loaded), size: formatSize(it.size) })
    case 'done':
      return t('uploads.done')
    case 'canceled':
      return t('uploads.canceled')
    case 'error':
      return it.error ? uploadErrorText(it.error) : t('uploads.error')
  }
}
</script>

<template>
  <section v-if="items.length > 0" class="upload-panel" :aria-label="t('uploads.title')">
    <header class="head">
      <h2 class="title">{{ title }}</h2>
      <button v-if="active > 1" type="button" class="btn btn-quiet small" @click="cancelAll">{{ t('uploads.cancelAll') }}</button>
      <button v-if="finished > 0" type="button" class="btn btn-quiet small" @click="clearFinished">{{ t('uploads.clear') }}</button>
      <button
        type="button"
        class="icon-btn"
        :aria-label="collapsed ? t('uploads.expand') : t('uploads.collapse')"
        :aria-expanded="!collapsed"
        @click="collapsed = !collapsed"
      >
        <Icon :name="collapsed ? 'chevronUp' : 'chevronDown'" />
      </button>
    </header>
    <ul v-show="!collapsed" class="list">
      <li v-for="it in items" :key="it.id" class="row" :class="`s-${it.status}`">
        <div class="info">
          <span class="name" :title="it.name">{{ it.name }}</span>
          <span class="status" :class="{ err: it.status === 'error' }">{{ statusText(it) }}</span>
          <progress
            v-if="it.status === 'uploading' || it.status === 'paused' || it.status === 'queued'"
            class="bar"
            :value="it.loaded"
            :max="Math.max(it.size, 1)"
            :aria-label="t('uploads.progressOf', { name: it.name })"
          />
        </div>
        <div class="actions">
          <button
            v-if="it.status === 'uploading' || it.status === 'queued'"
            type="button"
            class="icon-btn"
            :aria-label="t('uploads.pause', { name: it.name })"
            @click="pauseUpload(it.id)"
          >
            <Icon name="pause" :size="16" />
          </button>
          <button
            v-if="it.status === 'paused'"
            type="button"
            class="icon-btn"
            :aria-label="t('uploads.resume', { name: it.name })"
            @click="resumeUpload(it.id)"
          >
            <Icon name="play" :size="16" />
          </button>
          <button
            v-if="it.status === 'error'"
            type="button"
            class="icon-btn"
            :aria-label="t('uploads.retry', { name: it.name })"
            @click="resumeUpload(it.id)"
          >
            <Icon name="refresh" :size="16" />
          </button>
          <button
            v-if="it.status !== 'done' && it.status !== 'canceled'"
            type="button"
            class="icon-btn"
            :aria-label="t('uploads.cancel', { name: it.name })"
            @click="cancelUpload(it.id)"
          >
            <Icon name="x" :size="16" />
          </button>
          <Icon v-if="it.status === 'done'" name="check" :size="16" class="ok" />
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
/* Not ".panel": AppShell's scoped .panel would also match this root element. */
.upload-panel {
  position: fixed;
  right: 16px;
  bottom: 16px;
  z-index: 90;
  width: min(380px, calc(100vw - 32px));
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-2);
  overflow: hidden;
}
.head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 6px 6px 16px;
  background: var(--color-surface-2);
}
.title {
  flex: 1;
  font-size: 13px;
  font-weight: 600;
}
.small {
  height: 28px;
  padding: 0 8px;
  font-size: 12px;
}
.list {
  max-height: 280px;
  margin: 0;
  padding: 0;
  overflow: auto;
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 8px 8px 16px;
  border-top: 1px solid var(--color-border-subtle);
}
.info {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status {
  font-size: 12px;
  color: var(--color-text-muted);
}
.status.err {
  color: var(--color-danger);
}
.bar {
  width: 100%;
  height: 4px;
  margin-top: 2px;
  appearance: none;
  border: none;
  border-radius: 2px;
  background: var(--color-surface-3);
  overflow: hidden;
}
.bar::-webkit-progress-bar {
  background: var(--color-surface-3);
}
.bar::-webkit-progress-value {
  background: var(--color-accent);
}
.bar::-moz-progress-bar {
  background: var(--color-accent);
}
.s-paused .bar::-webkit-progress-value {
  background: var(--color-warn);
}
.actions {
  display: flex;
  align-items: center;
}
.actions .icon-btn {
  width: 32px;
  height: 32px;
}
.ok {
  margin-right: 8px;
  color: var(--color-ok);
}
</style>
