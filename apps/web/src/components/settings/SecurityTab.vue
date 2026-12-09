<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { getRecoveryCodeCount, listAccountSessions } from '../../api/account'
import { listAudit } from '../../api/links'
import type { AuditEvent } from '../../api/types'
import { useInstanceStatus } from '../../composables/useInstanceStatus'
import { loadProfile, useProfile } from '../../composables/useProfile'
import { t } from '../../i18n/settings'
import { formatDate, formatDateTime } from '../../lib/format'
import { relativeTime } from '../../lib/inbox'
import { actionLabel, actorLabel, eventSubject } from '../../lib/links'
import { securitySummary } from '../../lib/settings'
import { activityUrl } from '../../router/routes'
import { useRoute } from '../../router/useRoute'
import Icon from '../Icon.vue'
import PasswordSection from './PasswordSection.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'
import TwoFactorSection from './TwoFactorSection.vue'

const { profile } = useProfile()
const { alerts, refreshInstanceStatus } = useInstanceStatus()
const { onLinkClick } = useRoute()

const recoveryCodes = ref<number | null>(null)
const sessionCount = ref<number | null>(null)
const recent = ref<AuditEvent[] | null>(null)
const recentFailed = ref(false)

async function loadFacts(): Promise<void> {
  // Each fact is optional: the summary just ignores the ones that could not be read.
  const [codes, sessions] = await Promise.allSettled([getRecoveryCodeCount(), listAccountSessions()])
  recoveryCodes.value = codes.status === 'fulfilled' ? codes.value.unused : null
  sessionCount.value = sessions.status === 'fulfilled' ? sessions.value.length : null
}

async function loadRecent(): Promise<void> {
  try {
    recent.value = (await listAudit({ limit: 3 })).items
  } catch {
    recentFailed.value = true
  }
}

onMounted(() => {
  void loadFacts()
  void loadRecent()
  void loadProfile()
  void refreshInstanceStatus()
})

// A password change signs the other sessions out and moves the date; new recovery codes change the count.
function onCredentialsChanged(): void {
  void loadFacts()
  void loadProfile()
  void loadRecent()
}

const summary = computed(() =>
  securitySummary({
    recoveryCodes: recoveryCodes.value,
    sessions: sessionCount.value,
    passwordChangedAt: profile.value?.password_changed_at ?? null,
    alerts: alerts.value,
  }),
)
</script>

<template>
  <TabHeader :title="t('tab.security.label')" :description="t('tab.security.description')" />

  <section class="summary" :class="summary.ok ? 'good' : 'warn'" :aria-label="t('security.summaryAria')" role="status">
    <Icon :name="summary.ok ? 'check' : 'alert'" :size="22" />
    <div class="text">
      <strong>{{ summary.ok ? t('security.allGood') : t('security.attention', { count: summary.warnings.length }) }}</strong>
      <ul v-if="!summary.ok">
        <li v-for="w in summary.warnings" :key="w">{{ w }}</li>
      </ul>
      <p v-else>{{ t('security.allGoodText') }}</p>
      <p class="facts">
        <span>{{ t('security.factTwoFactor') }}</span>
        <span v-if="recoveryCodes !== null">{{ t('security.factCodes', { count: recoveryCodes }) }}</span>
        <span v-if="sessionCount !== null">{{ t('security.factSessions', { count: sessionCount }) }}</span>
        <span v-if="profile?.password_changed_at">{{ t('security.factPassword', { date: formatDate(profile.password_changed_at) }) }}</span>
        <span v-if="profile?.totp_enrolled_at">{{ t('security.factAuthenticator', { date: formatDate(profile.totp_enrolled_at) }) }}</span>
      </p>
    </div>
  </section>

  <PasswordSection @changed="onCredentialsChanged" />
  <TwoFactorSection @changed="onCredentialsChanged" />

  <SettingsCard :title="t('security.recentTitle')" :description="t('security.recentDescription')">
    <p v-if="recentFailed" class="muted">{{ t('security.recentFailed') }}</p>
    <p v-else-if="recent === null" class="muted" role="status">{{ t('common.loading') }}</p>
    <p v-else-if="recent.length === 0" class="muted">{{ t('security.recentEmpty') }}</p>
    <ul v-else class="events">
      <li v-for="e in recent" :key="e.id">
        <span class="what">
          {{ actionLabel(e.action) }}
          <span v-if="e.result !== 'ok'" class="res">{{ e.result === 'denied' ? t('activity.refused') : t('activity.failed') }}</span>
        </span>
        <span class="meta">
          {{ actorLabel(e.actor) }}<template v-if="eventSubject(e)"> · {{ eventSubject(e) }}</template>
        </span>
        <span class="when" :title="formatDateTime(e.at)">{{ relativeTime(e.at) }}</span>
      </li>
    </ul>
    <a class="all" :href="activityUrl()" @click="onLinkClick($event, activityUrl())">{{ t('security.seeAll') }}</a>
  </SettingsCard>
</template>

<style scoped>
.summary {
  display: flex;
  gap: 14px;
  padding: 16px 20px;
  border-radius: var(--radius-lg);
}
.summary.good {
  background: var(--color-ok-soft);
  color: var(--color-ok-text);
}
.summary.warn {
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
}
.text {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  font-size: 13px;
  line-height: 1.5;
}
.text strong {
  font-size: 15px;
}
.text ul {
  margin: 0;
  padding-left: 18px;
}
.text p {
  margin: 0;
}
.facts {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 14px;
  margin-top: 6px !important;
  font-size: 12px;
  opacity: 0.85;
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.events {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.events li {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 2px 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.events li:last-child {
  border-bottom: none;
}
.what {
  font-weight: 600;
}
.res {
  margin-left: 6px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  background: var(--color-hover);
  color: var(--color-warn-text);
  font-size: 11px;
}
.meta {
  grid-row: 2;
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.when {
  grid-row: 1 / span 2;
  grid-column: 2;
  align-self: center;
  color: var(--color-text-muted);
  font-size: 12px;
  white-space: nowrap;
}
.all {
  align-self: flex-start;
  font-size: 13px;
  font-weight: 600;
}
</style>
