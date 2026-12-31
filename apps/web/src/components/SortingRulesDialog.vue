<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { describeError } from '../api/client'
import { listSortingRules, previewSortingRule, setSortingRules, type SortingRule, type SortingRulePreview } from '../api/sorting'
import { useSpaces } from '../composables/useSpaces'
import { t } from '../i18n/sorting'
import { groupNames, joinTarget, LAYOUTS, newRule, problemText, ruleCondition, splitTarget, type Layout } from '../lib/sorting-rules'
import AppDialog from './AppDialog.vue'
import Icon from './Icon.vue'

// The rules that suggest a destination in "To sort": the list, in order of priority, and the form of one rule, which
// shows what it would do while it is being written. Each change is saved at once.
const emit = defineEmits<{ close: []; changed: [] }>()

const KINDS = ['photos', 'images', 'videos', 'documents', 'audio', 'archives', 'other', 'any'] as const
const PREVIEW_DELAY = 300

const { spaces } = useSpaces()
const writable = computed(() => spaces.value.filter((s) => !s.read_only))

const rules = ref<SortingRule[]>([])
const loading = ref(true)
const busy = ref(false)
const error = ref<string | null>(null)

const draft = ref<SortingRule | null>(null)
const folder = ref('')
const layout = ref<Layout>('yearFullDay')
const sample = ref('IMG_20261230_142501.jpg')
const preview = ref<SortingRulePreview | null>(null)

async function load(): Promise<void> {
  try {
    rules.value = await listSortingRules()
  } catch (e) {
    error.value = describeError(e)
  } finally {
    loading.value = false
  }
}
void load()

/** Saves the list; false (and the error shown) when the server refuses it. */
async function save(next: SortingRule[]): Promise<boolean> {
  if (busy.value) return false
  busy.value = true
  error.value = null
  try {
    rules.value = await setSortingRules(next)
    emit('changed')
    return true
  } catch (e) {
    error.value = describeError(e)
    return false
  } finally {
    busy.value = false
  }
}

function toggle(r: SortingRule): void {
  void save(rules.value.map((x) => (x.id === r.id ? { ...x, enabled: !x.enabled } : x)))
}

function remove(r: SortingRule): void {
  void save(rules.value.filter((x) => x.id !== r.id))
}

function shift(i: number, delta: number): void {
  const next = [...rules.value]
  const [r] = next.splice(i, 1)
  if (r) next.splice(i + delta, 0, r)
  void save(next)
}

const spaceName = (id: string): string => spaces.value.find((s) => s.id === id)?.name ?? t('rules.unknownSpace')

// ---- The form ------------------------------------------------------------------------------

function open(r: SortingRule): void {
  error.value = null
  preview.value = null
  // Only the form of a simple rule has the menu that holds the date part of the target.
  const split = r.mode === 'pattern' ? { folder: r.target, layout: 'custom' as const } : splitTarget(r.target)
  folder.value = split.folder
  layout.value = split.layout
  draft.value = { ...r }
}

// A pattern rule always writes its target in full: its variables can be anywhere.
const inFull = computed(() => draft.value?.mode === 'pattern' || layout.value === 'custom')

function setLayout(next: Layout): void {
  // Going to "custom" starts from what was chosen so far.
  if (next === 'custom') folder.value = joinTarget(folder.value, layout.value)
  layout.value = next
}

function setMode(mode: SortingRule['mode']): void {
  if (!draft.value || draft.value.mode === mode) return
  if (mode === 'pattern') setLayout('custom')
  else {
    const split = splitTarget(folder.value)
    folder.value = split.folder
    layout.value = split.layout
  }
  draft.value.mode = mode
}

const variables = computed(() => {
  const own = draft.value?.mode === 'pattern' ? groupNames(draft.value.pattern) : []
  return [...new Set([...own, 'year', 'month', 'day'])]
})

const targetInput = ref<HTMLInputElement | null>(null)
function insert(name: string): void {
  const el = targetInput.value
  const at = el?.selectionStart ?? folder.value.length
  const end = el?.selectionEnd ?? at
  folder.value = `${folder.value.slice(0, at)}<${name}>${folder.value.slice(end)}`
  el?.focus()
}

const rule = computed<SortingRule | null>(() => (draft.value ? { ...draft.value, target: joinTarget(folder.value, inFull.value ? 'custom' : layout.value) } : null))
const usesDate = computed(() => /<(year|month|day)>/.test(rule.value?.target ?? ''))

let timer: ReturnType<typeof setTimeout> | undefined
let ctrl: AbortController | undefined
async function refreshPreview(r: SortingRule): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  try {
    const res = await previewSortingRule(r, sample.value.trim(), mine.signal)
    if (!mine.signal.aborted) preview.value = res
  } catch {
    if (!mine.signal.aborted) preview.value = null // saving says what is wrong
  }
}
watch([rule, sample], () => {
  clearTimeout(timer)
  ctrl?.abort()
  const r = rule.value
  if (r) timer = setTimeout(() => void refreshPreview(r), PREVIEW_DELAY)
}, { deep: true })
onBeforeUnmount(() => {
  clearTimeout(timer)
  ctrl?.abort()
})

// A pattern not typed yet is not a mistake.
const problem = computed(() => {
  const p = preview.value?.problem
  if (!p || (p.code === 'pattern' && draft.value?.pattern.trim() === '')) return null
  return problemText(p)
})
const canSave = computed(() => !busy.value && !!rule.value && rule.value.name.trim() !== '' && preview.value !== null && preview.value.problem === null)

async function submit(): Promise<void> {
  const r = rule.value
  if (!r || !canSave.value) return
  if (await save(r.id === '' ? [...rules.value, r] : rules.value.map((x) => (x.id === r.id ? r : x)))) draft.value = null
}

function close(): void {
  // Escape leaves the form first.
  if (draft.value) draft.value = null
  else emit('close')
}
</script>

<template>
  <AppDialog :title="draft ? t(draft.id === '' ? 'rules.newTitle' : 'rules.editTitle') : t('rules.title')" :busy="busy" @close="close">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>

    <template v-if="!draft">
      <p class="hint">{{ t('rules.intro') }}</p>
      <p v-if="loading" class="hint" role="status">{{ t('rules.loading') }}</p>
      <p v-else-if="rules.length === 0" class="empty">{{ t('rules.empty') }}</p>
      <ol v-else class="rules">
        <li v-for="(r, i) in rules" :key="r.id" :class="{ off: !r.enabled }">
          <input type="checkbox" :checked="r.enabled" :disabled="busy" :aria-label="t('rules.enabled', { name: r.name })" @change="toggle(r)" />
          <div class="text">
            <span class="name">{{ r.name }}</span>
            <span class="line">{{ ruleCondition(r) }}</span>
            <span class="line"><Icon name="folder" :size="14" />{{ t('rules.summary', { target: r.target || t('rules.root'), space: spaceName(r.space_id) }) }}</span>
          </div>
          <div class="tools">
            <button type="button" class="icon-btn" :disabled="busy || i === 0" :aria-label="t('rules.up', { name: r.name })" @click="shift(i, -1)"><Icon name="arrowUp" :size="16" /></button>
            <button type="button" class="icon-btn" :disabled="busy || i === rules.length - 1" :aria-label="t('rules.down', { name: r.name })" @click="shift(i, 1)"><Icon name="arrowDown" :size="16" /></button>
            <button type="button" class="icon-btn" :disabled="busy" :aria-label="t('rules.edit', { name: r.name })" @click="open(r)"><Icon name="pencil" :size="16" /></button>
            <button type="button" class="icon-btn" :disabled="busy" :aria-label="t('rules.delete', { name: r.name })" @click="remove(r)"><Icon name="trash" :size="16" /></button>
          </div>
        </li>
      </ol>
    </template>

    <form v-else id="rule-form" class="form" @submit.prevent="submit">
      <div class="field">
        <label for="rule-name">{{ t('rules.name') }}</label>
        <input id="rule-name" v-model="draft.name" class="input" type="text" maxlength="100" autocomplete="off" :placeholder="t('rules.namePlaceholder')" />
      </div>

      <div class="field">
        <span id="rule-mode" class="label">{{ t('rules.mode') }}</span>
        <div class="modes" role="group" aria-labelledby="rule-mode">
          <button v-for="m in (['simple', 'pattern'] as const)" :key="m" type="button" :aria-pressed="draft.mode === m" :class="{ on: draft.mode === m }" @click="setMode(m)">{{ t(`rules.mode.${m}`) }}</button>
        </div>
      </div>
      <div v-if="draft.mode === 'simple'" class="pair">
        <div class="field">
          <label for="rule-kind">{{ t('rules.kind') }}</label>
          <select id="rule-kind" v-model="draft.kind" class="input">
            <option v-for="k in KINDS" :key="k" :value="k">{{ t(`rules.kind.${k}`) }}</option>
          </select>
        </div>
        <div class="field">
          <label for="rule-contains">{{ t('rules.contains') }}</label>
          <input id="rule-contains" v-model="draft.contains" class="input" type="text" autocomplete="off" />
        </div>
      </div>
      <div v-else class="field">
        <label for="rule-pattern">{{ t('rules.pattern') }}</label>
        <input id="rule-pattern" v-model="draft.pattern" class="input mono" type="text" maxlength="500" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="^IMG_(?<year>\d{4})(?<month>\d{2})(?<day>\d{2})_" aria-describedby="rule-pattern-hint" />
        <p id="rule-pattern-hint" class="hint">{{ t('rules.patternHint') }}</p>
      </div>

      <div class="field">
        <label for="rule-space">{{ t('rules.space') }}</label>
        <select id="rule-space" v-model="draft.space_id" class="input">
          <option v-for="s in writable" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
      </div>
      <div class="field">
        <label for="rule-folder">{{ t(inFull ? 'rules.target' : 'rules.folder') }}</label>
        <input id="rule-folder" ref="targetInput" v-model="folder" class="input" :class="{ mono: inFull }" type="text" maxlength="500" autocomplete="off" spellcheck="false" aria-describedby="rule-folder-hint" />
        <p v-if="inFull" class="vars">
          <span>{{ t('rules.variables') }}</span>
          <button v-for="v in variables" :key="v" type="button" class="var" @click="insert(v)">&lt;{{ v }}&gt;</button>
        </p>
        <p id="rule-folder-hint" class="hint">{{ t('rules.targetHint') }}</p>
      </div>
      <div v-if="draft.mode === 'simple'" class="field">
        <label for="rule-layout">{{ t('rules.layout') }}</label>
        <select id="rule-layout" class="input" :value="layout" @change="setLayout(($event.target as HTMLSelectElement).value as Layout)">
          <option v-for="l in [...Object.keys(LAYOUTS), 'custom']" :key="l" :value="l">{{ t(`rules.layout.${l as Layout}`) }}</option>
        </select>
      </div>
      <p v-if="usesDate" class="hint">{{ t('rules.dateHint') }}</p>

      <div class="try">
        <div class="field">
          <label for="rule-sample">{{ t('rules.sample') }}</label>
          <input id="rule-sample" v-model="sample" class="input" type="text" autocomplete="off" spellcheck="false" />
        </div>
        <div aria-live="polite">
          <p v-if="problem" class="bad"><Icon name="alert" :size="16" />{{ problem }}</p>
          <template v-else-if="preview && !preview.problem">
            <p v-if="sample.trim() !== ''" :class="preview.sample_path ? 'good' : 'hint'">
              <Icon v-if="preview.sample_path" name="check" :size="16" />{{ preview.sample_path ? t('rules.sampleTo', { path: preview.sample_path }) : t('rules.sampleNo') }}
            </p>
            <p class="hint">{{ preview.total === 0 ? t('rules.noneWaiting') : t('rules.matches', { count: preview.matches, total: preview.total }) }}</p>
            <ul v-if="preview.examples.length > 0" class="examples">
              <li v-for="e in preview.examples" :key="e.name">{{ t('rules.example', { name: e.name, path: e.path }) }}</li>
            </ul>
          </template>
        </div>
      </div>
    </form>

    <template #footer>
      <template v-if="draft">
        <button type="button" class="btn" @click="draft = null">{{ t('rules.back') }}</button>
        <button type="submit" form="rule-form" class="btn btn-primary" :disabled="!canSave">{{ busy ? t('rules.saving') : t('rules.save') }}</button>
      </template>
      <button v-else type="button" class="btn btn-primary" :disabled="loading || busy" @click="open(newRule(writable[0]?.id ?? ''))"><Icon name="plus" :size="16" />{{ t('rules.add') }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
p {
  margin: 0;
}
.hint {
  color: var(--color-text-muted);
  font-size: 13px;
}
.empty {
  padding: 16px;
  border-radius: 12px;
  background: var(--color-surface-2);
  font-size: 14px;
}
.rules {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.rules li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  padding: 10px 8px 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
}
.rules li.off .text {
  opacity: 0.6;
}
.text {
  display: flex;
  flex: 1 1 180px;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.name {
  font-size: 14px;
  font-weight: 600;
}
.line {
  color: var(--color-text-muted);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.line svg {
  margin-right: 4px;
  vertical-align: -2px;
}
.tools {
  display: flex;
  margin-left: auto;
}
.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.pair {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 14px;
}
.modes {
  display: flex;
  gap: 4px;
}
.modes button {
  flex: 1;
  height: 38px;
  border: none;
  border-radius: 10px;
  background: var(--color-surface-2);
  color: inherit;
  font-size: 13px;
  font-weight: 500;
}
.modes button.on {
  background: var(--color-inverse);
  color: var(--color-inverse-text);
  font-weight: 600;
}
.mono,
.var {
  font-family: ui-monospace, Consolas, monospace;
  font-size: 13px;
}
.vars {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}
.var {
  min-height: 28px;
  padding: 2px 8px;
  border: 1px solid var(--color-border-ctl);
  border-radius: 8px;
  background: var(--color-surface);
  color: var(--color-accent-text);
}
.try {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border-radius: 12px;
  background: var(--color-surface-2);
}
.try > div:last-child {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.good,
.bad {
  font-size: 14px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.good {
  color: var(--color-ok-text);
}
.bad {
  color: var(--color-warn-text);
}
.good svg,
.bad svg {
  margin-right: 6px;
  vertical-align: -3px;
}
.examples {
  margin: 0;
  padding-left: 18px;
  color: var(--color-text-muted);
  font-size: 12px;
  overflow-wrap: anywhere;
}
</style>
