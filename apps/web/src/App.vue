<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import AppShell from './components/AppShell.vue'
import Icon from './components/Icon.vue'
import Lightbox from './components/Lightbox.vue'
import ToastHost from './components/ToastHost.vue'
import { installSessionExpiry, useAuth } from './composables/useAuth'
import { installDuplicatesPolling, stopDuplicatesPolling } from './composables/useDuplicates'
import { installInboxRefresh, refreshInboxCount } from './composables/useInbox'
import { loadReceiving } from './composables/useReceiving'
import { installInstanceStatus, stopInstanceStatus } from './composables/useInstanceStatus'
import { installJobs, stopJobs } from './composables/useJobs'
import { installNotifications, stopNotifications } from './composables/useNotifications'
import { clearProfile, loadProfile } from './composables/useProfile'
import { loadRemoteDisks } from './composables/useRemoteDisks'
import { loadSpaces } from './composables/useSpaces'
import { pushToast } from './composables/useToasts'
import { parseRoute, settingsUrl, trashUrl } from './router/routes'
import { navigate, useRoute } from './router/useRoute'
import { t } from './i18n/shell'
import { queryParam } from './lib/search'
import DriveView from './views/DriveView.vue'
import DuplicatesView from './views/DuplicatesView.vue'
import FavoritesView from './views/FavoritesView.vue'
import AllSpacesView from './views/AllSpacesView.vue'
import HomeView from './views/HomeView.vue'
import ImportView from './views/ImportView.vue'
import InboxView from './views/InboxView.vue'
import InstallView from './views/InstallView.vue'
import LinksView from './views/LinksView.vue'
import LoginView from './views/LoginView.vue'
import PhotosView from './views/PhotosView.vue'
import RemoteDiskView from './views/RemoteDiskView.vue'
import SearchView from './views/SearchView.vue'
import SettingsView from './views/SettingsView.vue'
import SetupView from './views/SetupView.vue'
import TrashView from './views/TrashView.vue'

const { path, search } = useRoute()
const { status, refreshAuth } = useAuth()
const route = computed(() => parseRoute(path.value))

installSessionExpiry(() => path.value)
onMounted(() => void refreshAuth())

// Route guard: the URL follows the authentication state.
watch(
  [status, route],
  ([s, r]) => {
    // The install page is public: a phone opens it without a session.
    if (r.name === 'install') return
    if (s === 'setup' && r.name !== 'setup') navigate('/setup', { replace: true })
    else if (s === 'anonymous' && r.name !== 'login') navigate('/login', { replace: true })
    else if (s === 'authenticated' && (r.name === 'login' || r.name === 'setup')) navigate('/', { replace: true })
    // The activity log moved into the Settings page.
    else if (r.name === 'activity') navigate(settingsUrl('activity'), { replace: true })
    // The trash of a space is the unified trash filtered on that space.
    else if (r.name === 'spacetrash') navigate(trashUrl(r.spaceId), { replace: true })
    // The archive and the hidden items moved into the Settings page.
    else if (r.name === 'archive' || r.name === 'hidden') navigate(settingsUrl('archive'), { replace: true })
  },
  { immediate: true },
)

installInboxRefresh()
// The sidebar badge follows the navigation too: scans and moves change the inbox without an upload.
watch([status, path], ([s]) => {
  if (s === 'authenticated') void refreshInboxCount()
})

watch(status, (s, old) => {
  if (s === 'authenticated') {
    void loadSpaces()
    void loadReceiving()
    void loadRemoteDisks()
    void loadProfile()
    installDuplicatesPolling()
    installInstanceStatus()
    installNotifications()
    installJobs()
  } else {
    stopDuplicatesPolling()
    stopInstanceStatus()
    stopJobs()
    stopNotifications()
    clearProfile()
  }
  if (s === 'anonymous' && old === 'authenticated') pushToast(t('app.signedOut'))
})

// The tab title follows the page and the language.
const pageTitle = computed(() => {
  const r = route.value
  switch (r.name) {
    case 'drive':
    case 'remote':
      return t('title.drive')
    case 'trash':
    case 'spacetrash':
      return t('title.trash')
    case 'home':
      return t('title.home')
    case 'allspaces':
      return t('title.allSpaces')
    case 'activity':
      return t('title.settings')
    case 'notfound':
      return t('title.notFound')
    case 'settings':
    case 'photos':
    case 'search':
    case 'favorites':
    case 'inbox':
    case 'duplicates':
    case 'import':
    case 'archive':
    case 'hidden':
    case 'links':
    case 'login':
    case 'setup':
    case 'install':
      return t(`title.${r.name}`)
  }
})
watch(pageTitle, (title) => (document.title = `${title} · e-drive`), { immediate: true })
</script>

<template>
  <InstallView v-if="route.name === 'install'" />
  <div v-else-if="status === 'loading'" class="splash" role="status" :aria-label="t('app.loading')">
    <Icon name="refresh" :size="28" class="spin" />
  </div>
  <div v-else-if="status === 'unreachable'" class="splash" role="alert">
    <Icon name="alert" :size="32" />
    <p>{{ t('app.unreachable') }}</p>
    <button type="button" class="btn" @click="refreshAuth">{{ t('app.retry') }}</button>
  </div>
  <SetupView v-else-if="status === 'setup'" />
  <LoginView v-else-if="status === 'anonymous'" />
  <template v-else>
  <AppShell>
    <DriveView v-if="route.name === 'drive'" :space-id="route.spaceId" :path="route.path" :select="queryParam(search, 'select') ?? undefined" />
    <TrashView v-else-if="route.name === 'trash' || route.name === 'spacetrash'" />
    <RemoteDiskView v-else-if="route.name === 'remote'" :key="route.diskId" :disk-id="route.diskId" :path="route.path" />
    <AllSpacesView v-else-if="route.name === 'allspaces'" />
    <HomeView v-else-if="route.name === 'home'" />
    <PhotosView v-else-if="route.name === 'photos'" />
    <SearchView v-else-if="route.name === 'search'" />
    <FavoritesView v-else-if="route.name === 'favorites'" />
    <InboxView v-else-if="route.name === 'inbox'" />
    <DuplicatesView v-else-if="route.name === 'duplicates'" />
    <ImportView v-else-if="route.name === 'import'" />
    <SettingsView v-else-if="route.name === 'settings'" :tab="route.tab" />
    <LinksView v-else-if="route.name === 'links'" />
    <section v-else class="missing">
      <h1>{{ t('app.notFound') }}</h1>
      <a href="/">{{ t('app.backToDrive') }}</a>
    </section>
  </AppShell>
  <Lightbox />
  </template>
  <ToastHost />
</template>

<style scoped>
.splash {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  height: 100%;
  color: var(--color-text-muted);
}
.splash p {
  margin: 0;
}
.missing {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 100%;
}
</style>
