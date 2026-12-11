<script setup lang="ts">
import { onMounted, watchEffect } from 'vue'
import Icon from '../components/Icon.vue'
import { loadRemoteDisks, useRemoteDisks } from '../composables/useRemoteDisks'
import { useSpaces } from '../composables/useSpaces'
import { t } from '../i18n/drive'
import { t as tf } from '../i18n/federation'
import { t as ts } from '../i18n/shell'
import { driveUrl, remoteUrl, settingsUrl } from '../router/routes'
import { navigate, useRoute } from '../router/useRoute'

// The combined root of the Drive: every space is a top-level folder. With exactly one
// space there is nothing to choose, so the view goes straight into it (the breadcrumb of
// a space then hides "All spaces", otherwise it would lead back here and bounce).
const { onLinkClick } = useRoute()
const { spaces, loaded, loadError, loadSpaces } = useSpaces()
const { disks, loaded: disksLoaded } = useRemoteDisks()
onMounted(() => void loadRemoteDisks())

// Shares received from other e-drives are listed under the spaces; with some of them there is more than one place to
// choose from, so the single space is not entered automatically.
watchEffect(() => {
  const only = spaces.value.length === 1 ? spaces.value[0] : undefined
  if (loaded.value && disksLoaded.value && disks.value.length === 0 && only) navigate(driveUrl(only.id), { replace: true })
})
</script>

<template>
  <section class="view">
    <div class="head">
      <h1>{{ ts('title.allSpaces') }}</h1>
      <p v-if="spaces.length > 0" class="hint">{{ t('allSpaces.hint') }}</p>
    </div>

    <div v-if="!loaded" class="state" role="status">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('common.loading') }}</p>
    </div>
    <div v-else-if="loadError && spaces.length === 0" class="state" role="alert">
      <Icon name="alert" :size="36" />
      <p class="big">{{ t('home.loadFailed') }}</p>
      <p>{{ loadError }}</p>
      <button type="button" class="btn" @click="loadSpaces">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="spaces.length === 0" class="state">
      <Icon name="drive" :size="44" />
      <p class="big">{{ t('home.none') }}</p>
      <p>{{ t('allSpaces.noneHint') }}</p>
      <a :href="settingsUrl('spaces')" class="btn btn-primary" @click="onLinkClick($event, settingsUrl('spaces'))">
        {{ t('allSpaces.manage') }}
      </a>
    </div>
    <ul v-else class="cards" :aria-label="t('allSpaces.list')">
      <li v-for="s in spaces" :key="s.id">
        <a :href="driveUrl(s.id)" class="card" :class="`st-${s.status}`" @click="onLinkClick($event, driveUrl(s.id))">
          <Icon name="folder" :size="28" />
          <span class="info">
            <span class="name">{{ s.name }}</span>
            <span class="root">{{ t('allSpaces.root', { root: s.root }) }}</span>
          </span>
          <span v-if="s.status === 'offline'" class="tag">{{ ts('nav.offline') }}</span>
          <span v-else-if="s.status === 'suspended'" class="tag tag-dark">{{ ts('nav.suspended') }}</span>
          <span v-else-if="s.read_only" class="tag">
            <Icon name="lock" :size="13" />{{ ts('nav.readOnly') }}
          </span>
          <span v-else class="tag tag-ok">{{ ts('nav.online') }}</span>
        </a>
      </li>
    </ul>

    <section v-if="disks.length > 0" class="disks" aria-labelledby="disks-title">
      <div class="head">
        <h2 id="disks-title">{{ tf('fed.disks.title') }}</h2>
        <p class="hint">{{ tf('fed.disks.hint') }}</p>
      </div>
      <ul class="cards" :aria-label="tf('fed.disks.list')">
        <li v-for="d in disks" :key="d.id">
          <a :href="remoteUrl(d.id)" class="card" :class="d.state === 'gone' ? 'st-offline' : ''" @click="onLinkClick($event, remoteUrl(d.id))">
            <Icon :name="d.kind === 'folder' ? 'folder' : 'link'" :size="28" />
            <span class="info">
              <span class="name">{{ d.name }}</span>
              <span class="root">{{ tf('fed.disk.from', { issuer: d.issuer_name || d.issuer_url }) }}</span>
            </span>
            <span v-if="d.state === 'gone'" class="tag tag-dark">{{ tf('fed.disk.gone') }}</span>
            <span v-else class="tag">{{ d.role === 'editor' ? tf('fed.disk.editor') : tf('fed.disk.viewer') }}</span>
          </a>
        </li>
      </ul>
    </section>
  </section>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 24px;
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 16px;
}
h1 {
  margin: 0;
  font-size: 22px;
  font-weight: 600;
}
.disks {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 8px;
}
h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
}
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 12px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  color: var(--color-text);
  text-decoration: none;
  transition: background var(--transition);
}
.card:hover {
  background: var(--color-hover);
}
.info {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.name {
  overflow: hidden;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.root {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.st-offline .name {
  color: var(--color-text-muted);
}
.tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--color-text-muted);
}
.tag-ok {
  color: var(--color-text-2);
}
.tag-dark {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--color-inverse);
  color: var(--color-inverse-text);
  font-weight: 600;
}
.state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 48px 24px;
  color: var(--color-text-muted);
  text-align: center;
}
.state p {
  margin: 0;
}
.big {
  color: var(--color-text);
  font-size: 18px;
  font-weight: 600;
}
.btn {
  margin-top: 8px;
}
</style>
