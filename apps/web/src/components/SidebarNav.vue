<script setup lang="ts">
import { computed } from 'vue'
import { useSpaces } from '../composables/useSpaces'
import { t } from '../i18n/shell'
import { useDuplicates } from '../composables/useDuplicates'
import { useInbox } from '../composables/useInbox'
import {
  archiveUrl,
  driveUrl,
  duplicatesUrl,
  favoritesUrl,
  hiddenUrl,
  importUrl,
  inboxUrl,
  linksUrl,
  parseRoute,
  trashUrl,
} from '../router/routes'
import { useRoute } from '../router/useRoute'
import Icon from './Icon.vue'

defineEmits<{ 'create-space': [] }>()

const { path, onLinkClick } = useRoute()
const { spaces, loaded } = useSpaces()
const { count: inboxCount } = useInbox()
const { summary: dupSummary } = useDuplicates()

const route = computed(() => parseRoute(path.value))
const currentSpaceId = computed(() => {
  const r = route.value
  return r.name === 'drive' || r.name === 'trash' ? r.spaceId : null
})
const trashTarget = computed(() => currentSpaceId.value ?? spaces.value[0]?.id ?? null)
const onTrash = computed(() => route.value.name === 'trash')
</script>

<template>
  <nav class="nav" :aria-label="t('nav.main')">
    <div class="group-head">
      <a href="/" class="group" :aria-current="route.name === 'home' ? 'page' : undefined" @click="onLinkClick($event, '/')">
        <Icon name="drive" />
        <span>{{ t('nav.drive') }}</span>
      </a>
      <button type="button" class="icon-btn add" :aria-label="t('nav.addSpace')" :title="t('nav.addSpace')" @click="$emit('create-space')">
        <Icon name="plus" :size="16" />
      </button>
    </div>

    <ul class="spaces" :aria-label="t('nav.spaces')">
      <li v-for="s in spaces" :key="s.id">
        <a
          :href="driveUrl(s.id)"
          class="space"
          :class="[`st-${s.status}`, { current: currentSpaceId === s.id && !onTrash }]"
          :aria-current="currentSpaceId === s.id && !onTrash ? 'page' : undefined"
          @click="onLinkClick($event, driveUrl(s.id))"
        >
          <span class="dot" aria-hidden="true" />
          <span class="sname">{{ s.name }}</span>
          <span v-if="s.status === 'offline'" class="tag">{{ t('nav.offline') }}</span>
          <span v-else-if="s.status === 'suspended'" class="tag tag-dark">{{ t('nav.suspended') }}</span>
          <span v-else-if="s.read_only" class="ro" :title="t('nav.readOnly')">
            <Icon name="lock" :size="13" />
            <span class="visually-hidden">{{ t('nav.readOnlyShort') }}</span>
          </span>
        </a>
      </li>
      <li v-if="loaded && spaces.length === 0" class="none">{{ t('nav.noSpaces') }}</li>
    </ul>

    <a
      :href="inboxUrl()"
      class="item"
      :aria-current="route.name === 'inbox' ? 'page' : undefined"
      @click="onLinkClick($event, inboxUrl())"
    >
      <Icon name="inbox" />
      <span>{{ t('nav.inbox') }}</span>
      <span v-if="inboxCount > 0" class="badge"><span aria-hidden="true">{{ inboxCount > 99 ? '99+' : inboxCount }}</span><span class="visually-hidden">{{ t('nav.inboxBadge', { count: inboxCount }) }}</span></span>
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
    <a :href="archiveUrl()" class="item" :aria-current="route.name === 'archive' ? 'page' : undefined" @click="onLinkClick($event, archiveUrl())">
      <Icon name="archive" />
      <span>{{ t('nav.archive') }}</span>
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
    <a :href="hiddenUrl()" class="item" :aria-current="route.name === 'hidden' ? 'page' : undefined" @click="onLinkClick($event, hiddenUrl())">
      <Icon name="hide" />
      <span>{{ t('nav.hidden') }}</span>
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
.group-head {
  display: flex;
  align-items: center;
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
  flex: 1;
  font-weight: 600;
}
.group:hover,
.item:hover,
.space:hover {
  background: var(--color-hover);
  color: var(--color-text-2);
}
.group[aria-current='page'],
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
.add {
  width: 32px;
  height: 32px;
  color: var(--color-text-muted);
}
.spaces {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0 0 6px;
  padding: 0;
  list-style: none;
}
.space {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 32px;
  padding: 0 12px 0 42px;
  border-radius: 8px;
  color: var(--color-text-2);
  font-size: 13px;
  text-decoration: none;
  transition: background var(--transition);
}
.space.current {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-weight: 600;
}
.sname {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-ok);
}
.st-offline {
  color: var(--color-text-muted);
}
.st-offline .dot {
  width: 5px;
  height: 5px;
  margin: 0 1.5px;
  border: 1.5px solid var(--color-offline);
  background: transparent;
}
.st-suspended .dot {
  width: 8px;
  height: 3px;
  margin: 2.5px 0;
  border-radius: 2px;
  background: var(--color-warn);
}
.tag {
  margin-left: auto;
  font-size: 11px;
  color: var(--color-text-muted);
}
.tag-dark {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--color-inverse);
  color: var(--color-inverse-text);
  font-weight: 600;
}
.ro {
  margin-left: auto;
  color: var(--color-text-muted);
}
.none {
  padding: 4px 12px 4px 42px;
  font-size: 12px;
  color: var(--color-text-muted);
}
</style>
