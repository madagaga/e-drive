<script setup lang="ts">
import { computed } from 'vue'
import { useSpaces } from '../composables/useSpaces'
import { t } from '../i18n/shell'
import { useDuplicates } from '../composables/useDuplicates'
import { useInbox } from '../composables/useInbox'
import { useReceiving } from '../composables/useReceiving'
import {
  allSpacesUrl,
  duplicatesUrl,
  favoritesUrl,
  importUrl,
  inboxUrl,
  linksUrl,
  parseRoute,
  trashUrl,
} from '../router/routes'
import { useRoute } from '../router/useRoute'
import Icon from './Icon.vue'

const { path, onLinkClick } = useRoute()
const { spaces } = useSpaces()
const { summary: dupSummary } = useDuplicates()
const { enabled: receivingOn } = useReceiving()
const { count: inboxCount } = useInbox()

const route = computed(() => parseRoute(path.value))
const currentSpaceId = computed(() => {
  const r = route.value
  return r.name === 'drive' || r.name === 'trash' ? r.spaceId : null
})
const trashTarget = computed(() => currentSpaceId.value ?? spaces.value[0]?.id ?? null)
const onTrash = computed(() => route.value.name === 'trash')
const onSpace = computed(() => route.value.name === 'drive')
</script>

<template>
  <nav class="nav" :aria-label="t('nav.main')">
    <a
      :href="allSpacesUrl()"
      class="group"
      :class="{ within: onSpace }"
      :aria-current="route.name === 'allspaces' || route.name === 'home' ? 'page' : undefined"
      @click="onLinkClick($event, allSpacesUrl())"
    >
      <Icon name="drive" />
      <span>{{ t('nav.drive') }}</span>
    </a>
    <!-- The To sort entry exists only while the user has turned the receiving folder on. -->
    <a v-if="receivingOn" :href="inboxUrl()" class="item" :aria-current="route.name === 'inbox' ? 'page' : undefined" @click="onLinkClick($event, inboxUrl())">
      <Icon name="inbox" />
      <span>{{ t('nav.inbox') }}</span>
      <span v-if="inboxCount > 0" class="badge badge-warn"><span aria-hidden="true">{{ inboxCount > 99 ? '99+' : inboxCount }}</span><span class="visually-hidden">{{ t('nav.inboxBadge', { count: inboxCount }) }}</span></span>
    </a>
    <a
      :href="favoritesUrl()"
      class="item"
      :aria-current="route.name === 'favorites' ? 'page' : undefined"
      @click="onLinkClick($event, favoritesUrl())"
    >
      <Icon name="star" />
      <span>{{ t('nav.favorites') }}</span>
    </a>
    <a
      v-if="trashTarget"
      :href="trashUrl(trashTarget)"
      class="item"
      :aria-current="onTrash ? 'page' : undefined"
      @click="onLinkClick($event, trashUrl(trashTarget))"
    >
      <Icon name="trash" />
      <span>{{ t('nav.trash') }}</span>
    </a>
    <a href="/photos" class="item" :aria-current="route.name === 'photos' ? 'page' : undefined" @click="onLinkClick($event, '/photos')">
      <Icon name="photos" />
      <span>{{ t('nav.photos') }}</span>
    </a>
    <a :href="duplicatesUrl()" class="item" :aria-current="route.name === 'duplicates' ? 'page' : undefined" @click="onLinkClick($event, duplicatesUrl())">
      <Icon name="copy" />
      <span>{{ t('nav.duplicates') }}</span>
      <span v-if="dupSummary && dupSummary.groups > 0" class="badge badge-warn"><span aria-hidden="true">{{ dupSummary.groups > 99 ? '99+' : dupSummary.groups }}</span><span class="visually-hidden">{{ t('nav.duplicatesBadge', { count: dupSummary.groups }) }}</span></span>
    </a>
    <a :href="importUrl()" class="item" :aria-current="route.name === 'import' ? 'page' : undefined" @click="onLinkClick($event, importUrl())">
      <Icon name="download" />
      <span>{{ t('nav.import') }}</span>
    </a>
    <a :href="linksUrl()" class="item" :aria-current="route.name === 'links' ? 'page' : undefined" @click="onLinkClick($event, linksUrl())">
      <Icon name="link" />
      <span>{{ t('nav.links') }}</span>
    </a>
  </nav>
</template>

<style scoped>
.nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.group,
.item {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 40px;
  padding: 0 12px;
  border-radius: var(--radius);
  color: var(--color-text-2);
  font-size: 14px;
  font-weight: 500;
  text-decoration: none;
  transition: background var(--transition);
}
.group {
  font-weight: 600;
}
.group:hover,
.item:hover {
  background: var(--color-hover);
  color: var(--color-text-2);
}
.group[aria-current='page'],
.group.within,
.item[aria-current='page'] {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-weight: 600;
}
.badge {
  min-width: 20px;
  margin-left: auto;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--color-accent);
  color: #ffffff;
  font-size: 11px;
  font-weight: 700;
  line-height: 1.5;
  text-align: center;
}
.badge-warn {
  background: var(--color-warn);
  color: var(--color-warn-contrast);
}
</style>
