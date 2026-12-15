<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { deleteImportUpload, listImportArchives, uploadImportArchive, UploadAbortError, type ImportFolder, type ImportListing, type ImportOverview } from '../../api/imports'
import { describeError } from '../../api/client'
import { t } from '../../i18n/import'
import { formatSize } from '../../lib/format'
import {
  childPath,
  driveSummary,
  groupSelected,
  groupSummary,
  missingWarning,
  parentFolder,
  toggleGroup,
  uploadPercent,
  ARCHIVE_ACCEPT,
  validateArchiveFile,
  type ImportForm,
  type SourceChoice,
} from '../../lib/imports'
import Icon from '../Icon.vue'

const props = defineProps<{ form: ImportForm; settings: ImportOverview['settings']; disabled: boolean }>()
const emit = defineEmits<{ uploading: [busy: boolean] }>()

const path = ref('')
const listing = ref<ImportListing | null>(null)
const loading = ref(false)
const error = ref<string | null>(null)

const hasImportDir = computed(() => props.settings.import_dir !== null)

const choices = computed<{ id: SourceChoice; label: string; hint: string }[]>(() => [
  { id: 'folder', label: t('importSource.folder'), hint: t('importSource.folderHint') },
  { id: 'url', label: t('importSource.url'), hint: t('importSource.urlChoiceHint') },
  { id: 'upload', label: t('importSource.upload'), hint: t('importSource.uploadChoiceHint') },
  { id: 'drive', label: t('importSource.drive'), hint: t('importSource.driveHint') },
])

function choose(id: SourceChoice): void {
  if (id === 'drive' || props.disabled) return
  props.form.mode = id
  if (id !== 'folder') props.form.deleteArchives = false
}

// ---- Upload of archives ---------------------------------------------------------------------

/** A file on its way to the server (or that the server refused). */
interface Transfer {
  key: number
  name: string
  percent: number
  error: string | null
}

const transfers = ref<Transfer[]>([])
const sending = computed(() => transfers.value.some((x) => x.error === null))
watch(sending, (on) => emit('uploading', on), { immediate: true })
let nextKey = 0
const abort = new AbortController()
let queue: Promise<void> = Promise.resolve()

function pick(e: Event): void {
  const input = e.target as HTMLInputElement
  const files = [...(input.files ?? [])]
  input.value = '' // the same file can be picked again
  for (const file of files) {
    const key = nextKey++
    const tr: Transfer = { key, name: file.name, percent: 0, error: validateArchiveFile(file, props.settings.max_upload) }
    transfers.value.push(tr)
    // One archive at a time: the disk and the link of a small server are better used that way.
    if (tr.error === null) queue = queue.then(() => send(file, key))
  }
}

async function send(file: File, key: number): Promise<void> {
  const tr = (): Transfer | undefined => transfers.value.find((x) => x.key === key)
  try {
    const u = await uploadImportArchive(file, (sent, total) => { const x = tr(); if (x) x.percent = uploadPercent(sent, total) }, abort.signal)
    props.form.uploads = [...props.form.uploads, { id: u.id, name: u.name, size: u.size }]
    transfers.value = transfers.value.filter((x) => x.key !== key)
  } catch (e) {
    if (e instanceof UploadAbortError) return
    const x = tr()
    if (x) x.error = describeError(e)
  }
}

function dismiss(key: number): void {
  transfers.value = transfers.value.filter((x) => x.key !== key)
}

async function removeUpload(id: string): Promise<void> {
  props.form.uploads = props.form.uploads.filter((u) => u.id !== id)
  try {
    await deleteImportUpload(id)
  } catch {
    // already gone, or the server removes it by itself within a week
  }
}

onBeforeUnmount(() => abort.abort())

let seq = 0
async function load(): Promise<void> {
  const mine = ++seq
  loading.value = true
  error.value = null
  try {
    const l = await listImportArchives(path.value)
    if (mine === seq) listing.value = l
  } catch (e) {
    if (mine === seq) {
      listing.value = null
      error.value = describeError(e)
    }
  } finally {
    if (mine === seq) loading.value = false
  }
}

watch(
  () => [props.form.mode, hasImportDir.value, path.value],
  () => {
    if (props.form.mode === 'folder' && hasImportDir.value) void load()
  },
  { immediate: true },
)

function open(folder: string): void {
  path.value = childPath(path.value, folder)
}

function toggleEntry(p: string, on: boolean): void {
  const rest = props.form.selected.filter((x) => x !== p)
  props.form.selected = on ? [...rest, p] : rest
}

const checked = (e: Event): boolean => (e.target as HTMLInputElement).checked

const crumbs = computed(() => {
  const out = [{ name: t('importSource.root'), path: '' }]
  let acc = ''
  for (const part of path.value.split('/').filter(Boolean)) {
    acc = childPath(acc, part)
    out.push({ name: part, path: acc })
  }
  return out
})

// The drives the host mounted are cards at the top of the import folder; the other folders are rows.
const drives = computed<ImportFolder[]>(() => (listing.value && path.value === '' ? listing.value.folders.filter((f) => f.mount) : []))
const plainFolders = computed<ImportFolder[]>(() => (listing.value ? listing.value.folders.filter((f) => path.value !== '' || !f.mount) : []))
const empty = computed(() => listing.value !== null && drives.value.length === 0 && plainFolders.value.length === 0 && listing.value.groups.length === 0 && listing.value.files.length === 0)

function setGroup(g: Parameters<typeof toggleGroup>[0], on: boolean): void {
  props.form.selected = toggleGroup(g, props.form.selected, on)
}
</script>

<template>
  <div class="picker">
    <div class="choices" role="radiogroup" :aria-label="t('importSource.origin')">
      <button
        v-for="c in choices"
        :key="c.id"
        type="button"
        class="choice"
        role="radio"
        :aria-checked="form.mode === c.id"
        :disabled="c.id === 'drive' || disabled"
        :class="{ on: form.mode === c.id }"
        @click="choose(c.id)"
      >
        <strong>{{ c.label }}</strong>
        <small>{{ c.hint }}</small>
      </button>
    </div>

    <template v-if="form.mode === 'folder'">
      <div v-if="!hasImportDir" class="help">
        <p>{{ t('importSource.noDir') }}</p>
        <pre class="mono">- /media:/import:ro,rslave</pre>
        <p>{{ t('importSource.noDirDrives') }}</p>
      </div>

      <template v-else>
        <nav class="crumbs" :aria-label="t('importSource.folderNav')">
          <template v-for="(c, i) in crumbs" :key="c.path">
            <span v-if="i > 0" aria-hidden="true">/</span>
            <button type="button" class="crumb" :disabled="i === crumbs.length - 1" @click="path = c.path">{{ c.name }}</button>
          </template>
          <button v-if="path !== ''" type="button" class="btn btn-quiet up" @click="path = parentFolder(path)">{{ t('importSource.up') }}</button>
        </nav>

        <p v-if="error" class="err" role="alert">{{ error }}</p>
        <p v-else-if="loading && !listing" class="hint" role="status">{{ t('importSource.loading') }}</p>
        <template v-else-if="listing">
          <ul v-if="drives.length" class="drives" :aria-label="t('importSource.drives')">
            <li v-for="d in drives" :key="d.name" class="drive">
              <Icon name="drive" :size="20" />
              <div class="dinfo">
                <span class="name">{{ d.name }}</span>
                <small v-if="driveSummary(d)">{{ driveSummary(d) }}</small>
              </div>
              <label class="check" :title="t('importSource.importAll', { name: d.name })">
                <input type="checkbox" :checked="form.selected.includes(childPath(path, d.name))" :disabled="disabled" :aria-label="t('importSource.importAll', { name: d.name })" @change="toggleEntry(childPath(path, d.name), checked($event))" />
                <small>{{ t('importSource.all') }}</small>
              </label>
              <button type="button" class="btn" :disabled="disabled" @click="open(d.name)">{{ t('importSource.open') }}</button>
            </li>
          </ul>

          <ul v-if="listing.groups.length || plainFolders.length || listing.files.length" class="list">
            <li v-for="g in listing.groups" :key="g.name" class="item">
              <label class="check">
                <input type="checkbox" :checked="groupSelected(g, form.selected)" :disabled="disabled" @change="setGroup(g, checked($event))" />
                <Icon name="archive" :size="16" />
                <span class="name">{{ g.name }}</span>
                <small>{{ groupSummary(g) }}</small>
              </label>
              <p v-if="missingWarning(g)" class="warn">{{ missingWarning(g) }} {{ t('importSource.missingHint') }}</p>
              <ul v-if="g.parts.length > 1" class="parts">
                <li v-for="p in g.parts" :key="p.path">{{ p.name }} <small>{{ formatSize(p.size) }}</small></li>
              </ul>
            </li>
            <li v-for="f in plainFolders" :key="f.name" class="item folder">
              <label class="check">
                <input type="checkbox" :checked="form.selected.includes(childPath(path, f.name))" :disabled="disabled" @change="toggleEntry(childPath(path, f.name), checked($event))" />
                <Icon name="folder" :size="16" />
                <span class="name">{{ f.name }}</span>
                <small>{{ t('importSource.folderTag') }}</small>
              </label>
              <button type="button" class="btn btn-quiet" :disabled="disabled" @click="open(f.name)">{{ t('importSource.open') }}</button>
            </li>
            <li v-for="f in listing.files" :key="f.path" class="item">
              <label class="check">
                <input type="checkbox" :checked="form.selected.includes(f.path)" :disabled="disabled" @change="toggleEntry(f.path, checked($event))" />
                <Icon name="copy" :size="16" />
                <span class="name">{{ f.name }}</span>
                <small>{{ formatSize(f.size) }}</small>
              </label>
            </li>
          </ul>
          <p v-else-if="empty" class="hint">{{ t('importSource.empty') }}</p>
        </template>
        <p v-if="form.selected.length" class="hint">{{ t('importSource.selected', { count: form.selected.length }) }}</p>
      </template>
    </template>

    <template v-else-if="form.mode === 'url'">
      <label for="imp-urls" class="lbl">{{ t('importSource.urlsLabel') }}</label>
      <textarea
        id="imp-urls"
        v-model="form.urls"
        class="input urls mono"
        rows="3"
        spellcheck="false"
        autocomplete="off"
        placeholder="https://example.com/photos.zip"
        :disabled="disabled"
      />
      <p class="hint">
        {{ t('importSource.urlHint') }}
        {{ settings.allow_http ? t('importSource.urlRefused') : t('importSource.urlRefusedHttp') }}
        {{ t('importSource.urlHintEnd', { max: formatSize(settings.max_download) }) }}
      </p>
    </template>

    <template v-else>
      <div class="upload">
        <label class="btn" :class="{ off: disabled }">
          <Icon name="upload" :size="16" />{{ t('importSource.uploadPick') }}
          <input class="file" type="file" :accept="ARCHIVE_ACCEPT" multiple :disabled="disabled" @change="pick" />
        </label>
        <p class="hint">{{ t('importSource.uploadHint', { max: formatSize(settings.max_upload) }) }}</p>
        <ul v-if="form.uploads.length" class="list" :aria-label="t('importSource.uploadedList')">
          <li v-for="u in form.uploads" :key="u.id" class="item">
            <span class="check"><Icon name="archive" :size="16" /><span class="name">{{ u.name }}</span><small>{{ formatSize(u.size) }}</small></span>
            <button type="button" class="btn btn-quiet" :disabled="disabled" :aria-label="t('importSource.uploadRemove', { name: u.name })" @click="removeUpload(u.id)"><Icon name="x" :size="16" /></button>
          </li>
        </ul>
        <ul v-if="transfers.length" class="list">
          <li v-for="x in transfers" :key="x.key" class="item">
            <template v-if="x.error">
              <span class="err" role="alert">{{ t('importSource.uploadFailed', { name: x.name, error: x.error }) }}</span>
              <button type="button" class="btn btn-quiet" :aria-label="t('importSource.uploadRemove', { name: x.name })" @click="dismiss(x.key)"><Icon name="x" :size="16" /></button>
            </template>
            <template v-else>
              <span class="check" role="status">{{ t('importSource.uploadProgress', { name: x.name, percent: x.percent }) }}</span>
              <progress class="bar" max="100" :value="x.percent" />
            </template>
          </li>
        </ul>
      </div>
    </template>
  </div>
</template>

<style scoped>
.picker {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.choices {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px;
}
.choice {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
  color: var(--color-text);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.choice small {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.4;
}
.choice.on {
  border-color: var(--color-accent);
  background: var(--color-accent-soft);
}
.choice:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.help {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius);
  color: var(--color-text-2);
  font-size: 13px;
  line-height: 1.5;
}
.help p,
.help pre {
  margin: 0;
}
.help pre {
  padding: 6px 8px;
  border-radius: var(--radius);
  background: var(--color-surface);
  overflow-x: auto;
}
.check {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.check input {
  width: 16px;
  height: 16px;
  accent-color: var(--color-accent);
}
.crumbs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  font-size: 13px;
}
.crumb {
  padding: 2px 4px;
  border: none;
  background: none;
  color: var(--color-accent-text);
  font: inherit;
  cursor: pointer;
}
.crumb:disabled {
  color: var(--color-text);
  font-weight: 600;
  cursor: default;
}
.up {
  margin-left: auto;
}
.drives {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.drive {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}
.dinfo {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius);
}
.item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 4px 12px;
  padding: 8px 12px;
}
.item + .item {
  border-top: 1px solid var(--color-border-subtle);
}
.name {
  overflow-wrap: anywhere;
  font-weight: 600;
}
small {
  color: var(--color-text-muted);
  font-size: 12px;
}
.parts {
  flex-basis: 100%;
  margin: 0;
  padding-left: 40px;
  color: var(--color-text-muted);
  font-size: 12px;
  list-style: none;
}
.warn {
  flex-basis: 100%;
  margin: 0;
  color: var(--color-warn-text);
  font-size: 12px;
}
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.upload {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}
.upload .list {
  align-self: stretch;
}
.upload .btn {
  position: relative;
  cursor: pointer;
}
.upload .btn.off {
  opacity: 0.55;
  cursor: not-allowed;
}
.file {
  position: absolute;
  inset: 0;
  width: 100%;
  opacity: 0;
  cursor: inherit;
}
.bar {
  width: 100%;
  height: 6px;
  accent-color: var(--color-accent);
}
.err {
  margin: 0;
  color: var(--color-danger-text);
  font-size: 12px;
}
.mono {
  font-family: var(--font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.lbl {
  font-size: 13px;
  font-weight: 600;
}
.urls {
  resize: vertical;
  height: auto;
}
</style>
