<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { applyAlbum, getAlbum, previewAlbumApply } from '../api/albums'
import { describeError } from '../api/client'
import { listNodes, listSpaces } from '../api/spaces'
import type { AlbumApplyJob, AlbumApplyPreview, FsNode, Space } from '../api/types'
import { t } from '../i18n/albumApply'
import { busiestSpaceId, destinationPath, jobFraction, newFolderNameProblem, waitForApply } from '../lib/albumApply'
import { crumbs, parentOf } from '../lib/paths'
import { applyErrorText } from '../lib/serverReasons'
import AppDialog from './AppDialog.vue'
import Icon from './Icon.vue'

// "Apply as folder": choose a folder (any writable space, existing or new), preview what would move, run the
// move as a job with a progress, then show the report. The files are moved, never copied (see the server).
const props = defineProps<{ albumId: string; albumName: string }>()
const emit = defineEmits<{
  close: []
  /** The job finished while the dialog was open. */
  done: [job: AlbumApplyJob]
  /** The dialog was closed while the job still ran: the parent keeps watching it. */
  background: []
}>()

type Step = 'choose' | 'preview' | 'running' | 'result'
const step = ref<Step>('choose')

const spaces = ref<Space[]>([])
const spaceId = ref('')
const spacesLoaded = ref(false)
const cwd = ref('/')
const folders = ref<FsNode[]>([])
const loading = ref(false)
const newName = ref('')
const error = ref<string | null>(null)
const busy = ref(false)
const preview = ref<AlbumApplyPreview | null>(null)
const job = ref<AlbumApplyJob | null>(null)
let ctrl: AbortController | null = null
const pollCtrl = new AbortController()

const space = computed(() => spaces.value.find((s) => s.id === spaceId.value) ?? null)
const trail = computed(() => crumbs(cwd.value))
const nameProblem = computed(() => newFolderNameProblem(newName.value))
const nameError = computed(() => {
  switch (nameProblem.value) {
    case 'slash':
      return t('apply.nameSlash')
    case 'dots':
      return t('apply.nameDots')
    case 'control':
      return t('apply.nameControl')
    default:
      return null
  }
})
const dest = computed(() => destinationPath(cwd.value, newName.value))
const destLabel = computed(() => (dest.value === '' ? t('apply.rootName') : `/${dest.value}`))
const canPreview = computed(() => !busy.value && !loading.value && space.value !== null && nameProblem.value === null)

onMounted(async () => {
  try {
    const all = await listSpaces()
    spaces.value = all.filter((s) => s.status === 'active' && !s.read_only)
    spaceId.value = (await busiestSpace(spaces.value)) ?? spaces.value[0]?.id ?? ''
  } catch (e) {
    error.value = describeError(e)
  } finally {
    spacesLoaded.value = true
  }
})

/** The writable space holding the most photos of the album (the first on a tie); null when unknown. */
async function busiestSpace(writable: Space[]): Promise<string | null> {
  try {
    const view = await getAlbum(props.albumId)
    return busiestSpaceId(
      view.items.map((i) => i.space_id),
      writable.map((s) => s.id),
    )
  } catch {
    return null
  }
}

watch([spaceId, cwd], async ([sid, path]) => {
  if (!sid) return
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const res = await listNodes(sid, path, mine.signal)
    folders.value = res.items.filter((n) => n.kind === 'folder')
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    folders.value = []
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
})

watch(spaceId, () => {
  cwd.value = '/'
})

onBeforeUnmount(() => {
  ctrl?.abort()
  pollCtrl.abort()
})

async function showPreview(): Promise<void> {
  if (!canPreview.value) return
  busy.value = true
  error.value = null
  try {
    preview.value = await previewAlbumApply(props.albumId, { space_id: spaceId.value, path: dest.value })
    step.value = 'preview'
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function run(): Promise<void> {
  const p = preview.value
  if (!p || busy.value) return
  busy.value = true
  error.value = null
  try {
    job.value = await applyAlbum(props.albumId, { space_id: p.space_id, path: p.path })
    step.value = 'running'
    busy.value = false
    const st = await waitForApply(props.albumId, (j) => (job.value = j), pollCtrl.signal)
    if (st?.job) {
      job.value = st.job
      step.value = 'result'
      emit('done', st.job)
    }
  } catch (e) {
    busy.value = false
    error.value = describeError(e)
    if (step.value !== 'running') step.value = 'preview'
  }
}

function close(): void {
  if (step.value === 'running') emit('background')
  emit('close')
}

const sourceTotal = computed(() => preview.value?.sources.length ?? 0)
const summary = computed(() => {
  const p = preview.value
  if (!p) return ''
  return sourceTotal.value === 1
    ? t('apply.summaryOne', { count: p.movable })
    : t('apply.summary', { count: p.movable, folders: sourceTotal.value })
})
const title = computed(() => t('apply.title', { name: props.albumName }))
</script>

<template>
  <AppDialog :title="title" :busy="busy || step === 'running'" @close="close">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>

    <template v-if="step === 'choose'">
      <p class="note">{{ t('apply.intro') }}</p>
      <p v-if="spacesLoaded && spaces.length === 0" class="note">{{ t('apply.noSpace') }}</p>
      <template v-else>
        <div v-if="spaces.length > 1" class="field">
          <label for="apply-space">{{ t('apply.space') }}</label>
          <select id="apply-space" v-model="spaceId" class="input">
            <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </div>
        <nav class="trail" :aria-label="t('apply.trail')">
          <button type="button" class="crumb" :aria-current="cwd === '/' ? 'location' : undefined" @click="cwd = '/'">
            {{ space?.name ?? '' }}
          </button>
          <template v-for="c in trail" :key="c.path">
            <Icon name="chevronRight" :size="14" />
            <button type="button" class="crumb" :aria-current="c.path === cwd ? 'location' : undefined" @click="cwd = c.path">
              {{ c.name }}
            </button>
          </template>
        </nav>
        <ul class="list" :aria-busy="loading" :aria-label="t('apply.subfolders')">
          <li v-if="cwd !== '/'">
            <button type="button" class="row" @click="cwd = parentOf(cwd)">
              <Icon name="arrowLeft" :size="16" />
              <span>{{ t('apply.up') }}</span>
            </button>
          </li>
          <li v-for="f in folders" :key="f.id">
            <button type="button" class="row" @click="cwd = f.path">
              <Icon name="folder" :size="18" class="fold" />
              <span class="n">{{ f.name }}</span>
              <Icon name="chevronRight" :size="14" />
            </button>
          </li>
          <li v-if="!loading && folders.length === 0" class="empty">{{ t('apply.noSubfolders') }}</li>
        </ul>
        <div class="field">
          <label for="apply-new">{{ t('apply.newFolder') }}</label>
          <input
            id="apply-new"
            v-model="newName"
            class="input"
            :class="{ 'is-invalid': nameError !== null }"
            :aria-invalid="nameError !== null ? 'true' : undefined"
            aria-describedby="apply-new-hint"
            type="text"
            autocomplete="off"
            spellcheck="false"
            @keydown.enter.prevent="showPreview"
          />
          <p id="apply-new-hint" class="hint" :class="{ bad: nameError !== null }">{{ nameError ?? t('apply.newFolderHint') }}</p>
        </div>
        <p class="note" role="status">{{ t('apply.destination', { path: destLabel }) }}</p>
      </template>
    </template>

    <template v-else-if="step === 'preview' && preview">
      <p class="note">
        {{ preview.dest_exists ? t('apply.destination', { path: preview.path === '' ? t('apply.rootName') : '/' + preview.path }) : t('apply.destinationNew', { path: '/' + preview.path }) }}
      </p>
      <p class="big" role="status">{{ preview.movable === 0 ? t('apply.nothing') : summary }}</p>
      <table v-if="preview.sources.length > 0" class="sources">
        <caption>{{ t('apply.sources') }}</caption>
        <thead>
          <tr>
            <th scope="col">{{ t('apply.sourceFolder') }}</th>
            <th scope="col" class="num">{{ t('apply.sourceCount') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in preview.sources" :key="s.path">
            <td>{{ s.path === '' ? t('apply.rootName') : '/' + s.path }}</td>
            <td class="num">{{ s.count }}</td>
          </tr>
        </tbody>
      </table>
      <p v-if="preview.already_there > 0" class="note">{{ t('apply.alreadyThere', { count: preview.already_there }) }}</p>
      <p v-if="preview.other_space > 0" class="note">{{ t('apply.otherSpace', { count: preview.other_space }) }}</p>
      <p v-if="preview.missing > 0" class="note">{{ t('apply.missing', { count: preview.missing }) }}</p>
      <p v-if="preview.movable > 0" class="note">{{ t('apply.collisions') }}</p>
    </template>

    <template v-else-if="step === 'running' && job">
      <p class="big" role="status">{{ t('apply.running') }}</p>
      <progress class="bar" :max="Math.max(job.total, 1)" :value="Math.round(jobFraction(job) * Math.max(job.total, 1))" :aria-label="t('apply.running')"></progress>
      <p class="note">{{ t('apply.progress', { done: job.done, total: job.total }) }}</p>
      <p class="note">{{ t('apply.runningNote') }}</p>
    </template>

    <template v-else-if="step === 'result' && job">
      <p class="big" role="status">{{ t('apply.resultTitle') }}</p>
      <ul class="report">
        <li>{{ t('apply.moved', { count: job.moved }) }}</li>
        <li v-if="job.skipped > 0">{{ t('apply.skipped', { count: job.skipped }) }}</li>
        <li v-if="job.failed > 0" class="bad">{{ t('apply.failed', { count: job.failed }) }}</li>
      </ul>
      <template v-if="job.errors.length > 0">
        <p class="note">{{ t('apply.failures') }}</p>
        <ul class="report">
          <li v-for="(e, i) in job.errors" :key="i">{{ e.name }}: {{ applyErrorText(e) }}</li>
        </ul>
      </template>
      <p v-if="job.moved > 0" class="note">{{ t('apply.undoHint') }}</p>
    </template>

    <template #footer>
      <template v-if="step === 'choose'">
        <button type="button" class="btn" @click="close">{{ t('apply.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="!canPreview" @click="showPreview">
          {{ busy ? t('apply.checking') : t('apply.preview') }}
        </button>
      </template>
      <template v-else-if="step === 'preview'">
        <button type="button" class="btn" @click="step = 'choose'">{{ t('apply.back') }}</button>
        <button type="button" class="btn btn-primary" :disabled="busy || !preview || preview.movable === 0" @click="run">
          {{ t('apply.run') }}
        </button>
      </template>
      <template v-else>
        <button type="button" class="btn" :class="{ 'btn-primary': step === 'result' }" @click="close">{{ t('apply.close') }}</button>
      </template>
    </template>
  </AppDialog>
</template>

<style scoped>
.note {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.big {
  margin: 0;
  font-weight: 600;
}
.hint {
  margin: 4px 0 0;
  color: var(--color-text-muted);
  font-size: 12px;
}
.hint.bad,
.bad {
  color: var(--color-danger);
}
.trail {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  color: var(--color-text-muted);
}
.crumb {
  padding: 4px 6px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-muted);
  font-size: 13px;
}
.crumb:hover {
  background: var(--color-hover);
}
.crumb[aria-current='location'] {
  color: var(--color-text);
  font-weight: 600;
}
.list {
  height: 200px;
  margin: 0;
  padding: 4px;
  overflow: auto;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 38px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  font-size: 13px;
  text-align: left;
}
.row:hover {
  background: var(--color-hover);
}
.n {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fold {
  color: var(--color-accent);
}
.empty {
  padding: 12px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.sources {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.sources caption {
  padding-bottom: 6px;
  color: var(--color-text-muted);
  text-align: left;
}
.sources th,
.sources td {
  padding: 4px 8px;
  border-bottom: 1px solid var(--color-border);
  text-align: left;
  overflow-wrap: anywhere;
}
.sources .num {
  width: 80px;
  text-align: right;
}
.bar {
  width: 100%;
}
.report {
  margin: 0;
  padding-left: 18px;
  font-size: 13px;
}
</style>
