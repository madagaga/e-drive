<script setup lang="ts">
import { theme, type ThemeMode } from '../../composables/useTheme'
import Icon from '../Icon.vue'
import type { IconName } from '../icons'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

// The same state as the theme button of the header: changing one moves the other.
const options: ReadonlyArray<{ id: ThemeMode; label: string; hint: string; icon: IconName }> = [
  { id: 'system', label: 'System', hint: 'Follow the setting of your device', icon: 'monitor' },
  { id: 'light', label: 'Light', hint: 'Always use the light theme', icon: 'sun' },
  { id: 'dark', label: 'Dark', hint: 'Always use the dark theme', icon: 'moon' },
]
</script>

<template>
  <TabHeader title="Appearance" description="How e-drive looks on this device." />
  <SettingsCard title="Theme" description="Saved in this browser only: each device keeps its own choice.">
    <div class="cards" role="radiogroup" aria-label="Theme">
      <label v-for="o in options" :key="o.id" class="card" :class="{ on: theme === o.id }">
        <input v-model="theme" class="visually-hidden" type="radio" name="theme" :value="o.id" />
        <span class="ico"><Icon :name="o.icon" :size="22" /></span>
        <span class="name">{{ o.label }}</span>
        <span class="hint">{{ o.hint }}</span>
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
