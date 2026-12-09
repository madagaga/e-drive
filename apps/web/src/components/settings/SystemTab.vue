<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from 'vue'
import { getSystem } from '../../api/settings'
import { setAlerts } from '../../composables/useInstanceStatus'
import { useLoader } from '../../composables/useLoader'
import { formatDateTime } from '../../lib/format'
import { formatUptime, isSettingsTab } from '../../lib/settings'
import { settingsUrl } from '../../router/routes'
import { useRoute } from '../../router/useRoute'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'
import UpdatesSection from './UpdatesSection.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader(getSystem)
const { onLinkClick } = useRoute()

const tabUrl = (tab: string): string => (isSettingsTab(tab) ? settingsUrl(tab) : settingsUrl())

// The sidebar dot shows what this report says.
watch(data, (d) => d && setAlerts(d.alerts))

// While background work is going on the figures are read again, slowly; an idle server is left alone.
const busy = computed(() => data.value?.workers.some((w) => w.queued > 0 || w.running > 0) ?? false)
let timer: ReturnType<typeof setInterval> | null = null
watch(
  busy,
  (b) => {
    if (b && timer === null) timer = setInterval(() => void reload(), 10_000)
    if (!b && timer !== null) {
      clearInterval(timer)
      timer = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (timer !== null) clearInterval(timer)
})
</script>

<template>
  <TabHeader title="System" description="Version, helper tools, background work and alerts." />

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">Try again</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">Loading…</p>

  <template v-if="data">
    <SettingsCard title="Alerts">
      <p v-if="data.alerts.length === 0" class="ok"><Icon name="check" :size="16" />Nothing needs your attention.</p>
      <ul v-else class="alerts">
        <li v-for="a in data.alerts" :key="a.id" :class="a.severity">
          <Icon name="alert" :size="18" />
          <span>{{ a.message }}</span>
          <a :href="tabUrl(a.tab)" @click="onLinkClick($event, tabUrl(a.tab))">Open</a>
        </li>
      </ul>
    </SettingsCard>

    <SettingsCard title="Server">
      <dl class="facts">
        <dt>Version</dt>
        <dd>{{ data.version }}</dd>
        <dt>Running since</dt>
        <dd>{{ formatDateTime(data.started_at) }} ({{ formatUptime(data.uptime_seconds) }})</dd>
        <dt>Platform</dt>
        <dd>{{ data.os }} / {{ data.arch }}, {{ data.cpus }} {{ data.cpus === 1 ? 'CPU' : 'CPUs' }}</dd>
        <dt>Go</dt>
        <dd>{{ data.go_version }}</dd>
      </dl>
    </SettingsCard>

    <UpdatesSection />

    <SettingsCard title="Helper tools" description="Optional programs found on this machine. Without one, the feature it enables is turned off.">
      <ul class="tools">
        <li v-for="t in data.tools" :key="t.name">
          <span class="state" :class="t.found ? 'on' : 'off'" :title="t.found ? 'Found' : 'Not found'">
            <Icon :name="t.found ? 'check' : 'x'" :size="14" />
            <span class="visually-hidden">{{ t.found ? 'found' : 'not found' }}</span>
          </span>
          <div class="what">
            <strong>{{ t.name }}</strong>
            <span class="muted">{{ t.enables }}</span>
            <span v-if="t.found" class="muted mono">{{ t.version }} · {{ t.path }}</span>
            <span v-else class="muted">Not installed.</span>
          </div>
        </li>
      </ul>
    </SettingsCard>

    <SettingsCard title="Background work" description="Thumbnails, document text, duplicates and scans run quietly in the background.">
      <ul class="workers">
        <li v-for="w in data.workers" :key="w.id">
          <div class="line">
            <strong>{{ w.label }}</strong>
            <span class="counts">
              <span>{{ w.running }} running</span>
              <span>{{ w.queued }} queued</span>
              <span :class="{ bad: w.failed > 0 }">{{ w.failed }} failed</span>
            </span>
          </div>
          <p v-if="w.last_error" class="err">Last error: {{ w.last_error }}</p>
        </li>
      </ul>
      <div class="actions">
        <button type="button" class="btn" :disabled="loading" @click="reload()"><Icon name="refresh" :size="16" />Refresh</button>
      </div>
    </SettingsCard>
  </template>
</template>

<style scoped>
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.mono {
  font-family: var(--font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.alert {
  align-items: center;
}
.alert .btn {
  margin-left: auto;
}
.ok {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  color: var(--color-ok-text);
  font-size: 13px;
}
.alerts,
.tools,
.workers {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.alerts li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius);
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
  font-size: 13px;
}
.alerts li.critical {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}
.alerts li span {
  flex: 1;
}
.alerts li a {
  color: inherit;
  font-weight: 600;
}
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
.tools li {
  display: flex;
  gap: 12px;
}
.state {
  display: grid;
  flex: none;
  place-items: center;
  width: 22px;
  height: 22px;
  margin-top: 1px;
  border-radius: 50%;
}
.state.on {
  background: var(--color-ok-soft);
  color: var(--color-ok-text);
}
.state.off {
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
}
.what {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  font-size: 13px;
}
.workers li {
  padding-bottom: 10px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.workers li:last-child {
  padding-bottom: 0;
  border-bottom: none;
}
.line {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 12px;
}
.counts {
  display: flex;
  gap: 14px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.counts .bad {
  color: var(--color-warn-text);
  font-weight: 600;
}
.err {
  margin: 4px 0 0;
  color: var(--color-warn-text);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.actions {
  display: flex;
}
</style>
