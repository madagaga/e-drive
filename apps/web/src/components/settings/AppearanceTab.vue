<script setup lang="ts">
import { computed } from 'vue'
import { localePref, type LocalePref } from '../../i18n'
import { t } from '../../i18n/settings'
import { theme, type ThemeMode } from '../../composables/useTheme'
import Icon from '../Icon.vue'
import type { IconName } from '../icons'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

// The same state as the theme button of the header: changing one moves the other.
const options = computed<ReadonlyArray<{ id: ThemeMode; label: string; hint: string; icon: IconName }>>(() => [
  { id: 'system', label: t('appearance.system'), hint: t('appearance.systemHint'), icon: 'monitor' },
  { id: 'light', label: t('appearance.light'), hint: t('appearance.lightHint'), icon: 'sun' },
  { id: 'dark', label: t('appearance.dark'), hint: t('appearance.darkHint'), icon: 'moon' },
])

// Language names are always written in their own language, so they stay findable whatever the current one.
const languages = computed<ReadonlyArray<{ id: LocalePref; label: string; hint: string }>>(() => [
  { id: 'auto', label: t('appearance.languageAuto'), hint: t('appearance.languageAutoHint') },
  { id: 'en', label: 'English', hint: '' },
  { id: 'fr', label: 'Français', hint: '' },
])
</script>

<template>
  <TabHeader :title="t('appearance.title')" :description="t('appearance.description')" />
  <SettingsCard :title="t('appearance.theme')" :description="t('appearance.themeDescription')">
    <div class="cards" role="radiogroup" :aria-label="t('appearance.theme')">
      <label v-for="o in options" :key="o.id" class="card" :class="{ on: theme === o.id }">
        <input v-model="theme" class="visually-hidden" type="radio" name="theme" :value="o.id" />
        <span class="ico"><Icon :name="o.icon" :size="22" /></span>
        <span class="name">{{ o.label }}</span>
        <span class="hint">{{ o.hint }}</span>
      </label>
    </div>
  </SettingsCard>
  <SettingsCard :title="t('appearance.language')" :description="t('appearance.languageDescription')">
    <div class="cards" role="radiogroup" :aria-label="t('appearance.language')">
      <label v-for="l in languages" :key="l.id" class="card" :class="{ on: localePref === l.id }">
        <input v-model="localePref" class="visually-hidden" type="radio" name="language" :value="l.id" />
        <span class="name">{{ l.label }}</span>
        <span v-if="l.hint" class="hint">{{ l.hint }}</span>
      </label>
    </div>
  </SettingsCard>
</template>
<style scoped>
.cards {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
}
.card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  padding: 14px;
  border: 2px solid var(--color-border);
  border-radius: var(--radius-lg);
  cursor: pointer;
  transition: border-color var(--transition), background var(--transition);
}
.card:hover {
  background: var(--color-surface-2);
}
.card.on {
  border-color: var(--color-accent);
  background: var(--color-accent-softer);
}
.card:has(input:focus-visible) {
  outline: 2px solid var(--color-accent);
  outline-offset: 2px;
}
.ico {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  margin-bottom: 6px;
  border-radius: 50%;
  background: var(--color-surface-2);
}
.on .ico {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
}
.name {
  font-weight: 600;
}
.hint {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.4;
}
@media (max-width: 560px) {
  .cards {
    grid-template-columns: 1fr;
  }
}
</style>
