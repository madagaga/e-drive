<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { signOut } from '../composables/useAuth'
import { useProfile } from '../composables/useProfile'
import type { MenuItem } from '../composables/useMenu'
import { useMenu } from '../composables/useMenu'
import { theme, type ThemeMode } from '../composables/useTheme'
import { settingsUrl } from '../router/routes'
import { navigate, useRoute } from '../router/useRoute'
import ContextMenu from './ContextMenu.vue'
import Icon from './Icon.vue'
import NotificationBell from './NotificationBell.vue'
import type { IconName } from './icons'
import SearchBox from './SearchBox.vue'
import SidebarFooter from './SidebarFooter.vue'
import SidebarNav from './SidebarNav.vue'
import ActivityPanel from './ActivityPanel.vue'
import UploadPanel from './UploadPanel.vue'
import { getVersion } from '../api/client'
import { t } from '../i18n/shell'

const { path } = useRoute()
const { initial } = useProfile()
const navOpen = ref(false)
const version = ref('')
const { menu, openBelow, close } = useMenu()
const burger = ref<HTMLButtonElement | null>(null)
const side = ref<HTMLElement | null>(null)

// The mobile drawer: the focus moves into it when it opens and goes back to the burger when it closes.
function openNav(): void {
  navOpen.value = true
  void nextTick(() => side.value?.querySelector<HTMLElement>('a[href]')?.focus())
}
function closeNav(): void {
  if (!navOpen.value) return
  navOpen.value = false
  void nextTick(() => burger.value?.focus())
}

// Close the mobile drawer after any navigation.
watch(path, () => {
  navOpen.value = false
})

getVersion()
  .then((v) => (version.value = v.version))
  .catch(() => (version.value = ''))

function openThemeMenu(e: MouseEvent): void {
  const themeItems: MenuItem[] = [
    { id: 'system', label: t('shell.themeSystem'), icon: 'monitor' },
    { id: 'light', label: t('shell.themeLight'), icon: 'sun' },
    { id: 'dark', label: t('shell.themeDark'), icon: 'moon' },
  ]
  const items = themeItems.map((i) => ({ ...i, checked: theme.value === i.id }))
  openBelow(e.currentTarget as HTMLElement, items, (id) => (theme.value = id as ThemeMode), true)
}

function openAccountMenu(e: MouseEvent): void {
  openBelow(
    e.currentTarget as HTMLElement,
    [
      { id: 'settings', label: t('shell.settings'), icon: 'settings' },
      { id: 'logout', label: t('shell.signOut'), icon: 'logout', separator: true },
    ],
    (id) => (id === 'settings' ? navigate(settingsUrl()) : void signOut()),
    true,
  )
}

function themeIcon(): IconName {
  return theme.value === 'dark' ? 'moon' : theme.value === 'light' ? 'sun' : 'monitor'
}
</script>

<template>
  <div class="shell">
    <a class="skip" href="#main">{{ t('shell.skip') }}</a>
    <div v-if="navOpen" class="scrim" aria-hidden="true" @click="closeNav" />
    <aside ref="side" class="side" :class="{ open: navOpen }" @keydown.esc="closeNav">
      <div class="brand">
        <span class="logo"><Icon name="logo" /></span>
        <span class="wordmark">e-drive</span>
      </div>
      <SidebarNav />
      <div class="grow" />
      <SidebarFooter :version="version" />
    </aside>

    <div class="col">
      <header class="top">
        <button ref="burger" type="button" class="icon-btn burger" :aria-label="t('shell.openNav')" :aria-expanded="navOpen" @click="openNav">
          <Icon name="menu" :size="20" />
        </button>
        <SearchBox />
        <div class="grow" />
        <NotificationBell />
        <button type="button" class="icon-btn round" aria-haspopup="menu" :aria-label="t('shell.theme')" @click="openThemeMenu">
          <Icon :name="themeIcon()" :size="20" />
        </button>
        <button type="button" class="avatar" aria-haspopup="menu" :aria-label="t('shell.account')" @click="openAccountMenu">{{ initial }}</button>
      </header>
      <main id="main" class="panel" tabindex="-1">
        <slot />
      </main>
    </div>

    <div class="dock">
      <ActivityPanel />
      <UploadPanel />
    </div>
    <ContextMenu v-if="menu" :menu="menu" @close="close" />
  </div>
</template>

<style scoped>
/* The activity and upload panels share the bottom right corner, one above the other. */
.dock {
  position: fixed;
  right: 16px;
  bottom: 16px;
  z-index: 90;
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: none;
}
.shell {
  display: flex;
  height: 100%;
  background: var(--color-bg);
}
.skip {
  position: absolute;
  left: 8px;
  top: -48px;
  z-index: 300;
  padding: 8px 12px;
  border-radius: var(--radius);
  background: var(--color-surface);
}
.skip:focus {
  top: 8px;
}
.skip {
  color: var(--color-accent-text);
  font-weight: 600;
}
.side {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 8px;
  width: var(--sidebar-width);
  padding: 16px 12px;
  overflow-y: auto;
}
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 12px 12px;
}
.logo {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 9px;
  background: var(--color-accent);
  color: #ffffff;
}
.wordmark {
  font-family: var(--font-display);
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.01em;
}
.grow {
  flex: 1;
}
.col {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.top {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 16px 12px 0;
}
.round {
  width: 44px;
  height: 44px;
  border-radius: 50%;
}
.avatar {
  width: 36px;
  height: 36px;
  border: none;
  border-radius: 50%;
  background: var(--color-accent);
  color: #ffffff;
  font-weight: 600;
  font-size: 14px;
}
.burger {
  display: none;
}
.panel {
  position: relative;
  flex: 1;
  min-height: 0;
  margin: 0 16px 16px 0;
  overflow: hidden;
  border-radius: var(--radius-xl);
  background: var(--color-surface);
}
.panel:focus {
  outline: none;
}
.scrim {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: var(--color-scrim);
}

@media (max-width: 820px) {
  .side {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: 85;
    background: var(--color-bg);
    box-shadow: var(--shadow-2);
    visibility: hidden;
    transform: translateX(-105%);
    transition: transform var(--transition-slow);
  }
  .side.open {
    visibility: visible;
    transform: none;
  }
  .burger {
    display: inline-grid;
  }
  .top {
    padding-left: 8px;
  }
  .panel {
    margin: 0;
    border-radius: 0;
  }
}
</style>
