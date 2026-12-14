<script setup lang="ts">
import { computed } from 'vue'
import AccountTab from '../components/settings/AccountTab.vue'
import ActivityTab from '../components/settings/ActivityTab.vue'
import AppearanceTab from '../components/settings/AppearanceTab.vue'
import ArchiveHiddenTab from '../components/settings/ArchiveHiddenTab.vue'
import BackupTab from '../components/settings/BackupTab.vue'
import ParametersTab from '../components/settings/ParametersTab.vue'
import SecurityTab from '../components/settings/SecurityTab.vue'
import SessionsTab from '../components/settings/SessionsTab.vue'
import SpacesTab from '../components/settings/SpacesTab.vue'
import StorageTab from '../components/settings/StorageTab.vue'
import SystemTab from '../components/settings/SystemTab.vue'
import TabAlerts from '../components/settings/TabAlerts.vue'
import Icon from '../components/Icon.vue'
import { useInstanceStatus } from '../composables/useInstanceStatus'
import { t } from '../i18n/settings'
import { settingsUrl } from '../router/routes'
import { useRoute } from '../router/useRoute'
import { ACCOUNT_TABS, INSTANCE_TABS, type SettingsTab, type TabDef } from '../lib/settings'

const props = defineProps<{ tab: SettingsTab }>()

const { onLinkClick } = useRoute()
const { alerts } = useInstanceStatus()

const groups = computed<ReadonlyArray<{ id: string; label: string; tabs: readonly TabDef[] }>>(() => [
  { id: 'account', label: t('view.groupAccount'), tabs: ACCOUNT_TABS },
  { id: 'instance', label: t('view.groupInstance'), tabs: INSTANCE_TABS },
])

// Tabs that an alert points to get a dot.
const alertTabs = computed(() => new Set(alerts.value.map((a) => a.tab)))

const panels = {
  account: AccountTab,
  security: SecurityTab,
  sessions: SessionsTab,
  appearance: AppearanceTab,
  archive: ArchiveHiddenTab,
  spaces: SpacesTab,
  storage: StorageTab,
  backup: BackupTab,
  system: SystemTab,
  parameters: ParametersTab,
  activity: ActivityTab,
} as const

const panel = computed(() => panels[props.tab])
</script>

<template>
  <div class="settings">
    <nav class="side" :aria-label="t('view.nav')">
      <template v-for="g in groups" :key="g.id">
        <div :id="`settings-group-${g.id}`" class="group">{{ g.label }}</div>
        <ul :aria-labelledby="`settings-group-${g.id}`">
          <li v-for="d in g.tabs" :key="d.id">
            <a
              :href="settingsUrl(d.id)"
              class="tab"
              :aria-current="tab === d.id ? 'page' : undefined"
              @click="onLinkClick($event, settingsUrl(d.id))"
            >
              <Icon :name="d.icon" :size="18" />
              <span>{{ d.label }}</span>
              <span v-if="alertTabs.has(d.id)" class="dot" :title="t('view.needsAttention')"><span class="visually-hidden">{{ t('view.needsAttentionHidden') }}</span></span>
            </a>
          </li>
        </ul>
      </template>
    </nav>
    <div class="content">
      <div class="inner">
        <!-- The System tab lists every alert itself. -->
        <TabAlerts v-if="tab !== 'system'" :tab="tab" :alerts="alerts" />
        <component :is="panel" :key="tab" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings {
  display: flex;
  height: 100%;
  min-height: 0;
}
.side {
  display: flex;
  flex: none;
  flex-direction: column;
  width: 232px;
  padding: 20px 12px;
  overflow-y: auto;
  border-right: 1px solid var(--color-border-subtle);
}
.group {
  margin: 12px 12px 6px;
  color: var(--color-text-muted);
  font-family: var(--font-sans);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.group:first-child {
  margin-top: 0;
}
ul {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.tab {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 38px;
  padding: 0 12px;
  border-radius: var(--radius);
  color: var(--color-text-2);
  font-size: 14px;
  font-weight: 500;
  text-decoration: none;
  transition: background var(--transition);
}
.tab:hover {
  background: var(--color-hover);
  color: var(--color-text-2);
}
.tab[aria-current='page'] {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-weight: 600;
}
.dot {
  width: 8px;
  height: 8px;
  margin-left: auto;
  border-radius: 50%;
  background: var(--color-warn);
}
.content {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
}
.content:focus {
  outline: none;
}
.inner {
  display: flex;
  flex-direction: column;
  gap: 16px;
  width: 100%;
  max-width: 720px;
  padding: 24px 28px 40px;
}

@media (max-width: 820px) {
  .settings {
    flex-direction: column;
  }
  .side {
    flex-direction: row;
    align-items: center;
    width: auto;
    gap: 4px;
    padding: 8px 12px;
    overflow-x: auto;
    border-right: none;
    border-bottom: 1px solid var(--color-border-subtle);
  }
  .group {
    display: none;
  }
  ul {
    flex-direction: row;
  }
  .tab {
    white-space: nowrap;
  }
  .inner {
    padding: 16px 16px 32px;
  }
}
</style>
