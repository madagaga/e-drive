<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError } from '../api/client'
import { getProfile, listSettings, putSetting, updateProfile, type Setting } from '../api/settings'
import { createSpace, listMounts, type Mount } from '../api/spaces'
import { importUrl, settingsUrl } from '../router/routes'
import Icon from './Icon.vue'

// Optional steps shown once the account exists (the session cookie is already set). Every step can be skipped and
// redone later from Settings; leaving the wizard never depends on any of these calls succeeding.

const emit = defineEmits<{ done: [to: string] }>()

/** Setting that turns the check for new releases on or off; the toggle is shown only if the server has it. */
const UPDATE_CHECK_KEY = 'update_check'

type Step = 'spaces' | 'basics' | 'done'
const step = ref<Step>('spaces')
const busy = ref(false)
const error = ref<string | null>(null)

// Spaces
const mounts = ref<Mount[] | null>(null)
const picked = ref<Set<string>>(new Set())
const added = ref<string[]>([])
const free = computed(() => (mounts.value ?? []).filter((m) => m.space_id === null))

// Basics
const displayName = ref('')
const initialName = ref('')
const updateSetting = ref<Setting | null>(null)
const updateCheck = ref(true)

onMounted(async () => {
  try {
    mounts.value = await listMounts()
    picked.value = new Set(free.value.map((m) => m.name))
  } catch (e) {
    mounts.value = []
    error.value = describeError(e)
  }
})

function toggle(name: string): void {
  const next = new Set(picked.value)
  if (next.has(name)) next.delete(name)
  else next.add(name)
  picked.value = next
}

async function loadBasics(): Promise<void> {
  try {
    const p = await getProfile()
    displayName.value = p.display_name
    initialName.value = p.display_name
  } catch {
    // The field stays empty; it can be set from Settings > Account.
  }
  try {
    const { items } = await listSettings()
    const s = items.find((i) => i.key === UPDATE_CHECK_KEY) ?? null
    updateSetting.value = s
    if (s) updateCheck.value = s.value === 'true'
  } catch {
    updateSetting.value = null
  }
}

async function goBasics(): Promise<void> {
  error.value = null
  step.value = 'basics'
  await loadBasics()
}

async function addSpaces(): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = null
  const failed: string[] = []
  for (const m of free.value) {
    if (!picked.value.has(m.name) || added.value.includes(m.name)) continue
    try {
      await createSpace({ name: m.name, root: m.name })
      added.value = [...added.value, m.name]
    } catch (e) {
      failed.push(`${m.name}: ${describeError(e)}`)
    }
  }
  busy.value = false
  if (failed.length > 0) {
    error.value = `Some folders could not be added (${failed.join('; ')}). Skip this step to add them later.`
    return
  }
  await goBasics()
}

async function saveBasics(): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = null
  try {
    const name = displayName.value.trim()
    if (name !== '' && name !== initialName.value) await updateProfile(name)
    const s = updateSetting.value
    if (s && !s.locked && (s.value === 'true') !== updateCheck.value) {
      await putSetting(s.key, updateCheck.value ? 'true' : 'false')
    }
    step.value = 'done'
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

const links = [
  { to: '/', icon: 'folder', label: 'Drive', text: 'Browse and upload your files' },
  { to: '/photos', icon: 'photos', label: 'Photos', text: 'The timeline of your pictures and videos' },
  { to: importUrl(), icon: 'download', label: 'Import', text: 'Bring in files from a link, a drive or a Google Takeout' },
  { to: settingsUrl(), icon: 'settings', label: 'Settings', text: 'Spaces, security, backup and the rest' },
] as const
</script>

<template>
  <div v-if="step === 'spaces'" class="form">
    <div class="head">
      <h1>Add your folders</h1>
      <span class="sub">
        Step 4 of 6 · each folder of the data directory can become a space. Nothing is moved or written in it.
      </span>
    </div>
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
    </div>
    <p v-if="mounts === null" class="note">Looking for folders…</p>
    <p v-else-if="mounts.length === 0" class="note">
      No folder found in the data directory. Mount a disk or a share there, then add it from Settings › Spaces.
    </p>
    <ul v-else class="list">
      <li v-for="m in mounts" :key="m.name">
        <label class="mount" :class="{ used: m.space_id !== null || added.includes(m.name) }">
          <input
            type="checkbox"
            :checked="m.space_id !== null || added.includes(m.name) || picked.has(m.name)"
            :disabled="m.space_id !== null || added.includes(m.name) || busy"
            @change="toggle(m.name)"
          />
          <span class="mname">{{ m.name }}</span>
          <span class="mpath" :title="m.path">{{ m.path }}</span>
          <span v-if="m.space_id !== null || added.includes(m.name)" class="chip">Added</span>
        </label>
      </li>
    </ul>
    <button
      v-if="free.length > 0"
      type="button"
      class="btn btn-primary cta"
      :disabled="busy || picked.size === 0"
      @click="addSpaces"
    >
      {{ busy ? 'Adding…' : 'Add selected folders' }}
    </button>
    <button type="button" class="link muted start" :disabled="busy" @click="goBasics">
      {{ free.length > 0 ? 'Skip for now →' : 'Continue →' }}
    </button>
  </div>

  <form v-else-if="step === 'basics'" class="form" novalidate @submit.prevent="saveBasics">
    <div class="head">
      <h1>A few basics</h1>
      <span class="sub">Step 5 of 6 · all of this can be changed later in Settings.</span>
    </div>
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
    </div>
    <div class="field">
      <label for="dn">Your name</label>
      <input id="dn" v-model="displayName" class="input" type="text" maxlength="100" autocomplete="name" />
      <span class="hint">Shown in the sidebar.</span>
    </div>
    <label v-if="updateSetting" class="check">
      <input v-model="updateCheck" type="checkbox" :disabled="updateSetting.locked" />
      <span>
        Check for new versions
        <span class="hint block">
          {{ updateSetting.locked ? `Set by ${updateSetting.env}.` : 'At most once a day, from the GitHub releases.' }}
        </span>
      </span>
    </label>
    <button type="submit" class="btn btn-primary cta" :disabled="busy">{{ busy ? 'Saving…' : 'Continue' }}</button>
    <button type="button" class="link muted start" :disabled="busy" @click="step = 'done'">Skip for now →</button>
  </form>

  <div v-else class="form">
    <div class="head">
      <h1>You're all set</h1>
      <span class="sub">
        Step 6 of 6 ·
        <template v-if="added.length > 0">
          {{ added.length === 1 ? '1 space was' : `${added.length} spaces were` }} added and
          {{ added.length === 1 ? 'is' : 'are' }} being scanned.
        </template>
        <template v-else>No space yet: add one from Settings › Spaces when you are ready.</template>
      </span>
    </div>
    <ul class="links">
      <li v-for="l in links" :key="l.label">
        <a :href="l.to" class="dest" @click.prevent="emit('done', l.to)">
          <Icon :name="l.icon" />
          <span class="dlabel">{{ l.label }}</span>
          <span class="dtext">{{ l.text }}</span>
        </a>
      </li>
    </ul>
    <button type="button" class="btn btn-primary cta" @click="emit('done', '/')">Open e-drive</button>
  </div>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.head {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
h1 {
  font-family: var(--font-display);
  font-size: 30px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.sub {
  font-size: 14px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.note,
.hint {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.block {
  display: block;
}
.cta {
  height: 50px;
  border-radius: var(--radius-input);
  font-size: 15px;
  font-weight: 700;
}
.list,
.links {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 280px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.mount {
  display: grid;
  grid-template-columns: auto auto 1fr auto;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  cursor: pointer;
}
.mount.used {
  cursor: default;
  opacity: 0.6;
}
.mount input,
.check input {
  width: 18px;
  height: 18px;
  accent-color: var(--color-accent);
}
.mname,
.dlabel {
  font-weight: 600;
}
.mpath {
  min-width: 0;
  overflow: hidden;
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--color-text-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chip {
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--color-surface-2);
  font-size: 11px;
}
.check {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  font-size: 14px;
}
.dest {
  display: grid;
  grid-template-columns: auto auto 1fr;
  align-items: center;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  color: inherit;
  text-decoration: none;
}
.dest:hover {
  border-color: var(--color-accent);
}
.dtext {
  font-size: 13px;
  color: var(--color-text-muted);
}
.link {
  height: 40px;
  padding: 0;
  border: none;
  background: transparent;
  font-size: 14px;
  font-weight: 600;
}
.link.muted {
  color: var(--color-text-2);
}
.start {
  align-self: flex-start;
}
</style>
