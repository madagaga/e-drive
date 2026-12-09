<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { listImportArchives, type ImportListing, type ImportOverview, type ImportRoot } from '../../api/imports'
import { describeError } from '../../api/client'
import { formatSize } from '../../lib/format'
import {
  groupSelected,
  groupSummary,
  missingWarning,
  parentFolder,
  toggleGroup,
  type ImportForm,
  type SourceChoice,
} from '../../lib/imports'
import Icon from '../Icon.vue'

const props = defineProps<{ form: ImportForm; settings: ImportOverview['settings']; disabled: boolean }>()

const path = ref('')
const listing = ref<ImportListing | null>(null)
const loading = ref(false)
const error = ref<string | null>(null)

const hasImportDir = computed(() => props.settings.import_dir !== null)

const choices: { id: SourceChoice; label: string; hint: string }[] = [
  { id: 'folder', label: 'A folder of this server', hint: 'Archives you copied to the import folder, or an extracted Takeout.' },
  { id: 'url', label: 'A public link', hint: 'A direct download address (https).' },
  { id: 'drive', label: 'Google Drive', hint: 'Needs an OAuth client of your own: not available yet.' },
]

function choose(id: SourceChoice): void {
  if (id === 'drive' || props.disabled) return
  props.form.mode = id
  if (id === 'url') props.form.deleteArchives = false
}

let seq = 0
async function load(): Promise<void> {
  const mine = ++seq
  loading.value = true
  error.value = null
  try {
    const l = await listImportArchives(props.form.root, path.value)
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
  () => [props.form.mode, props.form.root, path.value],
  () => {
    if (props.form.mode === 'folder') void load()
  },
  { immediate: true },
)

function setRoot(root: ImportRoot): void {
  props.form.root = root
  props.form.selected = []
  path.value = ''
  if (root !== 'import') props.form.deleteArchives = false
}

function open(folder: string): void {
  path.value = path.value === '' ? folder : `${path.value}/${folder}`
}

function toggleFolder(folder: string, on: boolean): void {
  const p = path.value === '' ? folder : `${path.value}/${folder}`
  const rest = props.form.selected.filter((x) => x !== p)
  props.form.selected = on ? [...rest, p] : rest
}

function folderPath(folder: string): string {
  return path.value === '' ? folder : `${path.value}/${folder}`
}

const crumbs = computed(() => {
  const out = [{ name: props.form.root === 'import' ? 'Import folder' : 'Data folder', path: '' }]
  let acc = ''
  for (const part of path.value.split('/').filter(Boolean)) {
    acc = acc === '' ? part : `${acc}/${part}`
    out.push({ name: part, path: acc })
  }
  return out
})

function setGroup(g: Parameters<typeof toggleGroup>[0], on: boolean): void {
  props.form.selected = toggleGroup(g, props.form.selected, on)
}
</script>

<template>
  <div class="picker">
    <div class="choices" role="radiogroup" aria-label="Where the Takeout comes from">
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
      <div class="roots">
        <label class="radio">
          <input type="radio" name="imp-root" :checked="form.root === 'import'" :disabled="!hasImportDir || disabled" @change="setRoot('import')" />
          <span>Import folder</span>
        </label>
        <label class="radio">
          <input type="radio" name="imp-root" :checked="form.root === 'data'" :disabled="disabled" @change="setRoot('data')" />
          <span>Data folder</span>
        </label>
      </div>
      <p v-if="!hasImportDir" class="hint">
        No import folder is configured. Mount one at <span class="mono">/import</span> and set <span class="mono">EDRIVE_IMPORT_DIR</span> (see the deployment guide), or pick an extracted Takeout in the data folder.
      </p>

      <nav class="crumbs" aria-label="Folder">
        <template v-for="(c, i) in crumbs" :key="c.path">
          <span v-if="i > 0" aria-hidden="true">/</span>
          <button type="button" class="crumb" :disabled="i === crumbs.length - 1" @click="path = c.path">{{ c.name }}</button>
        </template>
        <button v-if="path !== ''" type="button" class="btn btn-quiet up" @click="path = parentFolder(path)">Up</button>
      </nav>

      <p v-if="error" class="err" role="alert">{{ error }}</p>
      <p v-else-if="loading && !listing" class="hint" role="status">Loading…</p>
      <template v-else-if="listing">
        <ul v-if="listing.groups.length || listing.folders.length" class="list">
          <li v-for="g in listing.groups" :key="g.name" class="item">
            <label class="check">
              <input type="checkbox" :checked="groupSelected(g, form.selected)" :disabled="disabled" @change="setGroup(g, ($event.target as HTMLInputElement).checked)" />
              <Icon name="archive" :size="16" />
              <span class="name">{{ g.name }}</span>
              <small>{{ groupSummary(g) }}</small>
            </label>
            <p v-if="missingWarning(g)" class="warn">{{ missingWarning(g) }} Download it too, or the photos it holds are missing.</p>
            <ul v-if="g.parts.length > 1" class="parts">
              <li v-for="p in g.parts" :key="p.path">{{ p.name }} <small>{{ formatSize(p.size) }}</small></li>
            </ul>
          </li>
          <li v-for="f in listing.folders" :key="f" class="item folder">
            <label class="check">
              <input type="checkbox" :checked="form.selected.includes(folderPath(f))" :disabled="disabled" @change="toggleFolder(f, ($event.target as HTMLInputElement).checked)" />
              <Icon name="folder" :size="16" />
              <span class="name">{{ f }}</span>
              <small>extracted Takeout</small>
            </label>
            <button type="button" class="btn btn-quiet" @click="open(f)">Open</button>
          </li>
        </ul>
        <p v-else class="hint">Nothing to import here: no .zip or .tgz archive, and no folder.</p>
      </template>
      <p v-if="form.selected.length" class="hint">{{ form.selected.length }} selected.</p>
    </template>

    <template v-else-if="form.mode === 'url'">
      <label for="imp-urls" class="lbl">Addresses (one per line)</label>
      <textarea
        id="imp-urls"
        v-model="form.urls"
        class="input urls mono"
        rows="3"
        spellcheck="false"
        autocomplete="off"
        placeholder="https://example.com/takeout-20240101T000000Z-001.zip"
        :disabled="disabled"
      />
      <p class="hint">
        Each address must download an archive straight away, without signing in: a public file server, a Dropbox share link. The links that Google e-mails you need your Google session and do not work here.
        Private and local addresses are refused<template v-if="!settings.allow_http">, and so is plain http</template>. An interrupted download is resumed. Up to {{ formatSize(settings.max_download) }} per archive.
      </p>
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
.roots {
  display: flex;
  gap: 16px;
  font-size: 13px;
}
.radio,
.check {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.radio input,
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
