<script setup lang="ts">
import { computed, ref } from 'vue'
import { isActive, jobName, progressRatio, statusText } from '../lib/jobs'
import { clearFinishedJobs, cancel, useJobs } from '../composables/useJobs'
import { t } from '../i18n/jobs'
import Icon from './Icon.vue'

// The background jobs of the server (bulk duplicate decisions, bulk trash operations), in the same corner and the same
// style as the uploads. It follows a job whatever page the user is on.

const { jobs: all, visible, active } = useJobs()
const collapsed = ref(false)

const finished = computed(() => visible.value.filter((j) => !isActive(j)).length)
const title = computed(() => {
  if (active.value > 0) return t('jobs.running', { count: active.value })
  const failed = visible.value.filter((j) => j.status === 'failed' || j.status === 'interrupted').length
  if (failed > 0) return t('jobs.failedCount', { count: failed })
  return t('jobs.title')
})
</script>

<template>
  <section v-if="all.length > 0 && visible.length > 0" class="activity-panel" :aria-label="t('jobs.title')">
    <header class="head">
      <h2 class="title">{{ title }}</h2>
      <button v-if="finished > 0" type="button" class="btn btn-quiet small" @click="clearFinishedJobs">{{ t('jobs.clear') }}</button>
      <button
        type="button"
        class="icon-btn"
        :aria-label="collapsed ? t('jobs.expand') : t('jobs.collapse')"
        :aria-expanded="!collapsed"
        @click="collapsed = !collapsed"
      >
        <Icon :name="collapsed ? 'chevronUp' : 'chevronDown'" />
      </button>
    </header>
    <ul v-show="!collapsed" class="list">
      <li v-for="j in visible" :key="j.id" class="row" :class="`s-${j.status}`">
        <div class="info">
          <span class="name">{{ jobName(j) }}</span>
          <span class="status" :class="{ err: j.status === 'failed' || j.status === 'interrupted' || (j.status === 'done' && j.result.failed > 0) }" :role="isActive(j) ? undefined : 'status'">{{
            statusText(j)
          }}</span>
          <progress
            v-if="isActive(j)"
            class="bar"
            :value="progressRatio(j) ?? undefined"
            :max="progressRatio(j) === null ? undefined : 1"
            :aria-label="t('jobs.progressOf', { name: jobName(j) })"
          />
        </div>
        <div class="actions">
          <button v-if="isActive(j)" type="button" class="icon-btn" :aria-label="t('jobs.cancel', { name: jobName(j) })" @click="cancel(j.id)">
            <Icon name="x" :size="16" />
          </button>
          <Icon v-else-if="j.status === 'done'" name="check" :size="16" class="ok" />
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.activity-panel {
  pointer-events: auto;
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
