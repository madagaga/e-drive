<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { listImportArchives, type ImportFolder, type ImportListing, type ImportOverview } from '../../api/imports'
import { describeError } from '../../api/client'
import { formatSize } from '../../lib/format'
import {
  childPath,
  driveSummary,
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
  { id: 'folder', label: 'Import folder or drive', hint: 'Files, folders and archives of this server, or a drive plugged into it.' },
  { id: 'url', label: 'A link', hint: 'Any direct download link, one per line.' },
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
  const out = [{ name: 'Import folder', path: '' }]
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
    <div class="choices" role="radiogroup" aria-label="Where the files come from">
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
        <p>
          No import folder is configured. Mount a folder or a drive of the host at <span class="mono">/import</span> and set
          <span class="mono">EDRIVE_IMPORT_DIR=/import</span>. With Docker Compose, add this volume to the e-drive service:
        </p>
        <pre class="mono">- /media:/import:ro,rslave</pre>
        <p>Drives plugged into the host then appear here as drives. Use a link instead if the files are online.</p>
      </div>

      <template v-else>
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
          <ul v-if="drives.length" class="drives" aria-label="Drives">
            <li v-for="d in drives" :key="d.name" class="drive">
              <Icon name="drive" :size="20" />
              <div class="dinfo">
                <span class="name">{{ d.name }}</span>
                <small v-if="driveSummary(d)">{{ driveSummary(d) }}</small>
              </div>
              <label class="check" :title="`Import all of ${d.name}`">
                <input type="checkbox" :checked="form.selected.includes(childPath(path, d.name))" :disabled="disabled" :aria-label="`Import all of ${d.name}`" @change="toggleEntry(childPath(path, d.name), checked($event))" />
                <small>All</small>
              </label>
              <button type="button" class="btn" :disabled="disabled" @click="open(d.name)">Open</button>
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
              <p v-if="missingWarning(g)" class="warn">{{ missingWarning(g) }} Add it too, or what it holds is missing.</p>
              <ul v-if="g.parts.length > 1" class="parts">
                <li v-for="p in g.parts" :key="p.path">{{ p.name }} <small>{{ formatSize(p.size) }}</small></li>
              </ul>
            </li>
            <li v-for="f in plainFolders" :key="f.name" class="item folder">
              <label class="check">
                <input type="checkbox" :checked="form.selected.includes(childPath(path, f.name))" :disabled="disabled" @change="toggleEntry(childPath(path, f.name), checked($event))" />
                <Icon name="folder" :size="16" />
                <span class="name">{{ f.name }}</span>
                <small>folder</small>
              </label>
              <button type="button" class="btn btn-quiet" :disabled="disabled" @click="open(f.name)">Open</button>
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
          <p v-else-if="empty" class="hint">Nothing here. Copy files, folders or archives into the import folder, or plug in a drive.</p>
        </template>
        <p v-if="form.selected.length" class="hint">{{ form.selected.length }} selected.</p>
      </template>
    </template>

    <template v-else-if="form.mode === 'url'">
      <label for="imp-urls" class="lbl">Links (one per line)</label>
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
        Each link must download a file or an archive straight away, without signing in: a public file server, a Dropbox share link. The links that Google e-mails you need your Google session and do not work here.
        Private and local addresses are refused<template v-if="!settings.allow_http">, and so is plain http</template>. An interrupted download is resumed. Up to {{ formatSize(settings.max_download) }} per file.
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
