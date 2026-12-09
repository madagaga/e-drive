<script setup lang="ts">
import { computed } from 'vue'
import type { ImportOverview } from '../../api/imports'
import type { Space } from '../../api/types'
import { validateImportForm, type ImportForm } from '../../lib/imports'
import Icon from '../Icon.vue'
import ImportSourcePicker from './ImportSourcePicker.vue'
import SettingsCard from './SettingsCard.vue'

const props = defineProps<{ form: ImportForm; settings: ImportOverview['settings']; spaces: Space[]; busy: boolean; running: boolean }>()
const emit = defineEmits<{ start: [dryRun: boolean] }>()

const writable = computed(() => props.spaces.filter((s) => s.status === 'active' && !s.read_only))
const problem = computed(() => validateImportForm(props.form, props.settings.allow_http))
const canDelete = computed(() => props.form.mode === 'folder' && props.form.root === 'import')
const locked = computed(() => props.busy || props.running)
</script>

<template>
  <SettingsCard
    title="Import a Google Takeout"
    description="Google Photos keeps its dates and places (kept in the database, the files are not modified); Google Drive comes as plain files. Nothing is ever deleted at Google."
  >
    <h3>1. Where is the Takeout?</h3>
    <ImportSourcePicker :form="form" :settings="settings" :disabled="locked" />

    <h3>2. Where should it go?</h3>
    <div v-if="writable.length === 0" class="alert alert-warn" role="status">
      <Icon name="alert" />
      <span>There is no space that accepts new files. Create one in the Spaces tab first.</span>
    </div>
    <div class="grid">
      <label class="sw"><input v-model="form.photosEnabled" type="checkbox" :disabled="locked" /><span>Google Photos</span></label>
      <div class="field">
        <div class="pair">
          <select v-model="form.photosSpace" class="input" aria-label="Space for Google Photos" :disabled="locked || !form.photosEnabled">
            <option value="">Choose a space…</option>
            <option v-for="s in writable" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <input v-model="form.photosFolder" class="input" type="text" aria-label="Folder for Google Photos" placeholder="Photos/Google" spellcheck="false" :disabled="locked || !form.photosEnabled" />
        </div>
        <fieldset class="layout" :disabled="locked || !form.photosEnabled">
          <legend class="sr">Layout of the photos</legend>
          <label class="radio"><input v-model="form.layout" type="radio" value="albums" /><span>Keep the folders of the Takeout (<em>Photos from 2020</em>, the albums)</span></label>
          <label class="radio"><input v-model="form.layout" type="radio" value="date" /><span>File by date: <em>year/month</em></span></label>
        </fieldset>
        <label class="radio"><input v-model="form.albums" type="checkbox" :disabled="locked || !form.photosEnabled" /><span>Recreate the Google Photos albums as e-drive albums</span></label>
      </div>

      <label class="sw"><input v-model="form.driveEnabled" type="checkbox" :disabled="locked" /><span>Google Drive</span></label>
      <div class="field">
        <div class="pair">
          <select v-model="form.driveSpace" class="input" aria-label="Space for Google Drive" :disabled="locked || !form.driveEnabled">
            <option value="">Choose a space…</option>
            <option v-for="s in writable" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <input v-model="form.driveFolder" class="input" type="text" aria-label="Folder for Google Drive" placeholder="Google Drive" spellcheck="false" :disabled="locked || !form.driveEnabled" />
        </div>
        <p class="hint">Google Docs, Sheets and Slides arrive as Office files and are imported as they are.</p>
      </div>
    </div>
    <p class="hint">
      A file whose content is already in the destination space is skipped, and still joins its album. The folders are created when they are missing; an existing name gets a numeric suffix, nothing is overwritten.
    </p>

    <label v-if="canDelete" class="radio del">
      <input v-model="form.deleteArchives" type="checkbox" :disabled="locked" />
      <span>Delete the archives from the import folder when everything was imported without an error <small>(needs a folder that is not mounted read-only)</small></span>
    </label>

    <p v-if="problem" class="hint" role="status">{{ problem }}</p>
    <div class="btns">
      <button type="button" class="btn" :disabled="locked || problem !== null" @click="emit('start', true)">
        <Icon name="eye" :size="16" />Simulate
      </button>
      <button type="button" class="btn btn-primary" :disabled="locked || problem !== null" @click="emit('start', false)">
        <Icon name="download" :size="16" />Import
      </button>
    </div>
    <p class="hint">A simulation reads the whole Takeout and writes nothing: it tells you what would be imported, what is already there, and whether there is room.</p>
  </SettingsCard>
</template>

<style scoped>
h3 {
  margin: 4px 0 0;
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--color-text-muted);
}
.alert {
  align-items: center;
}
.grid {
  display: grid;
  grid-template-columns: 140px minmax(0, 1fr);
  gap: 14px 16px;
  align-items: start;
  font-size: 13px;
}
.sw,
.radio {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.sw {
  padding-top: 8px;
  font-weight: 600;
}
.sw input,
.radio input {
  width: 16px;
  height: 16px;
  accent-color: var(--color-accent);
}
.field {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pair {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 8px;
}
.pair .input {
  height: 36px;
}
.layout {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  border: none;
}
.sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
}
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.del small {
  color: var(--color-text-muted);
}
.btns {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
@media (max-width: 640px) {
  .grid {
    grid-template-columns: 1fr;
  }
  .sw {
    padding-top: 0;
  }
  .pair {
    grid-template-columns: 1fr;
  }
}
</style>
