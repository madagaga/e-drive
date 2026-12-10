<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError } from '../../api/client'
import type { PhotoExclusion } from '../../api/types'
import { usePhotoExclusions } from '../../composables/usePhotoExclusions'
import { pushToast } from '../../composables/useToasts'
import { t } from '../../i18n/settings'
import { driveUrl } from '../../router/routes'
import { useRoute } from '../../router/useRoute'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

// "Do not include in Photos": the folders and spaces the owner left out of the library, with the way to put them back,
// and the folder names that are always left out. Nothing here touches the files; Drive still shows everything.

const { exclusions, defaults, loaded, load, setExcluded } = usePhotoExclusions()
const { onLinkClick } = useRoute()
const error = ref<string | null>(null)
const busy = ref<string | null>(null)

onMounted(async () => {
  try {
    await load()
  } catch (e) {
    error.value = describeError(e)
  }
})

const key = (e: PhotoExclusion): string => `${e.space_id}\n${e.path}`
const wholeSpace = (e: PhotoExclusion): boolean => e.path === '/' || e.path === ''
const label = (e: PhotoExclusion): string => (wholeSpace(e) ? t('photosExcl.wholeSpace', { space: e.space_name }) : `${e.space_name}${e.path}`)
const defaultList = computed(() => defaults.value.join(', '))

async function remove(e: PhotoExclusion): Promise<void> {
  busy.value = key(e)
  try {
    await setExcluded(e.space_id, e.path, false)
    pushToast(t('photosExcl.removed', { name: label(e) }), { kind: 'success' })
  } catch (err) {
    pushToast(describeError(err), { kind: 'error' })
  } finally {
    busy.value = null
  }
}
</script>

<template>
  <SettingsCard :title="t('photosExcl.title')" :description="t('photosExcl.description')">
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
      <button type="button" class="btn" @click="load()">{{ t('common.tryAgain') }}</button>
    </div>
    <p v-else-if="!loaded" class="muted" role="status">{{ t('common.loading') }}</p>
    <p v-else-if="exclusions.length === 0" class="muted">{{ t('photosExcl.none') }}</p>
    <ul v-else class="list" :aria-label="t('photosExcl.listAria')">
      <li v-for="e in exclusions" :key="key(e)">
        <Icon name="folder" :size="18" />
        <a class="path" :href="driveUrl(e.space_id, e.path)" @click="onLinkClick($event, driveUrl(e.space_id, e.path))">{{ label(e) }}</a>
        <button type="button" class="btn" :disabled="busy === key(e)" :aria-label="t('photosExcl.includeAria', { name: label(e) })" @click="remove(e)">
          {{ t('photosExcl.include') }}
        </button>
      </li>
    </ul>
    <p v-if="loaded && defaultList" class="muted">{{ t('photosExcl.defaults', { names: defaultList }) }}</p>
  </SettingsCard>
</template>

<style scoped>
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.alert {
  align-items: center;
}
.alert .btn {
  margin-left: auto;
}
.list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.list li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.list li:last-child {
  border-bottom: none;
}
.path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--color-text);
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>