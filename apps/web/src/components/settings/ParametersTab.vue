<script setup lang="ts">
import { reactive, watch } from 'vue'
import { describeError } from '../../api/client'
import { listSettings, putSetting, type Setting } from '../../api/settings'
import { useLoader } from '../../composables/useLoader'
import { pushToast } from '../../composables/useToasts'
import { t } from '../../i18n/settings'
import { formatSettingValue, joinValue, splitValue, unitsOf, validateValue } from '../../lib/settings'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader(listSettings)

interface Draft {
  amount: string
  unit: string
  on: boolean
  busy: boolean
  error: string | null
}

// What is typed in each row, by key. A row is dirty when it no longer matches the effective value.
const drafts = reactive<Record<string, Draft>>({})

function newDraft(s: Setting): Draft {
  const { amount, unit } = splitValue(s.kind, s.value)
  return { amount, unit, on: s.value === 'true', busy: false, error: null }
}

// Drafts are created when the settings arrive, never while rendering. A row keeps what was typed in it when
// another one is saved.
watch(data, (d) => {
  for (const s of d?.items ?? []) drafts[s.key] ??= newDraft(s)
}, { immediate: true })

function draftOf(s: Setting): Draft {
  return drafts[s.key] ?? newDraft(s)
}

function resetDraft(s: Setting): void {
  drafts[s.key] = newDraft(s)
}

/** The value the row would save, as the server writes it. */
function draftValue(s: Setting): string | null {
  const d = draftOf(s)
  return s.kind === 'bool' ? String(d.on) : joinValue(s.kind, d.amount, d.unit)
}

function dirty(s: Setting): boolean {
  return !s.locked && draftValue(s) !== s.value
}

async function save(s: Setting, value: string | null): Promise<void> {
  const d = draftOf(s)
  d.error = s.kind === 'bool' || value === null ? null : validateValue(s, value)
  if (value !== null && d.error) return
  d.busy = true
  try {
    const next = await putSetting(s.key, value)
    if (data.value) data.value = { ...data.value, items: data.value.items.map((x) => (x.key === s.key ? next : x)) }
    resetDraft(next)
    pushToast(t('parameters.saved', { label: s.label }), { kind: 'success' })
  } catch (e) {
    d.error = describeError(e)
    void reload()
  } finally {
    d.busy = false
  }
}

function saveDraft(s: Setting): Promise<void> {
  const v = draftValue(s)
  if (v === null) {
    draftOf(s).error = t('validate.wholeNumber')
    return Promise.resolve()
  }
  return save(s, v)
}

function resetToDefault(s: Setting): Promise<void> {
  return save(s, null)
}
</script>

<template>
  <TabHeader :title="t('tab.parameters.label')" :description="t('tab.parameters.description')" />

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">{{ t('common.tryAgain') }}</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">{{ t('common.loading') }}</p>

  <template v-if="data">
    <SettingsCard :title="t('parameters.editable')" :description="t('parameters.editableDescription')">
      <ul class="params">
        <li v-for="s in data.items" :key="s.key" class="param">
          <div class="info">
            <label :for="`p-${s.key}`" class="label">{{ s.label }}</label>
            <p class="desc">{{ s.description }}</p>
            <p v-if="s.locked" class="lock"><Icon name="lock" :size="13" />{{ t('parameters.lockedBy', { env: s.env, value: formatSettingValue(s) }) }}</p>
            <p v-else-if="s.source === 'stored'" class="note">{{ t('parameters.default', { value: formatSettingValue({ ...s, value: s.default }) }) }}</p>
          </div>

          <form class="control" novalidate @submit.prevent="saveDraft(s)">
            <label v-if="s.kind === 'bool'" class="switch">
              <input :id="`p-${s.key}`" v-model="draftOf(s).on" type="checkbox" role="switch" :disabled="s.locked || draftOf(s).busy" />
              <span>{{ draftOf(s).on ? t('value.on') : t('value.off') }}</span>
            </label>
            <template v-else>
              <input
                :id="`p-${s.key}`"
                v-model="draftOf(s).amount"
                class="input amount"
                :class="{ 'is-invalid': draftOf(s).error }"
                :aria-invalid="draftOf(s).error ? 'true' : undefined"
                type="text"
                inputmode="decimal"
                :disabled="s.locked || draftOf(s).busy"
              />
              <select v-if="unitsOf(s.kind).length > 1" v-model="draftOf(s).unit" class="input unit" :aria-label="t('parameters.unitAria', { label: s.label })" :disabled="s.locked || draftOf(s).busy">
                <option v-for="u in unitsOf(s.kind)" :key="u.id" :value="u.id">{{ u.label }}</option>
              </select>
              <span v-else class="unit-fixed">{{ unitsOf(s.kind)[0]?.label }}</span>
            </template>
            <template v-if="!s.locked">
              <button v-if="dirty(s)" type="submit" class="btn btn-primary" :disabled="draftOf(s).busy">{{ draftOf(s).busy ? t('common.saving') : t('common.save') }}</button>
              <button v-else-if="s.source === 'stored'" type="button" class="btn btn-quiet" :disabled="draftOf(s).busy" @click="resetToDefault(s)">{{ t('parameters.reset') }}</button>
            </template>
            <Icon v-else name="lock" :size="16" />
          </form>
          <p v-if="draftOf(s).error" class="err" role="alert">{{ draftOf(s).error }}</p>
        </li>
      </ul>
    </SettingsCard>

    <SettingsCard :title="t('parameters.fixed')" :description="t('parameters.fixedDescription')">
      <dl class="startup">
        <template v-for="x in data.startup" :key="x.key">
          <dt>{{ x.label }}</dt>
          <dd><span class="mono">{{ x.value }}</span><small>{{ x.env }}</small></dd>
        </template>
      </dl>
    </SettingsCard>
  </template>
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
.params {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.param {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px 16px;
  align-items: start;
  padding: 14px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.param:last-child {
  border-bottom: none;
}
.label {
  font-size: 14px;
  font-weight: 600;
}
.desc,
.note,
.lock {
  margin: 2px 0 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.lock {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--color-warn-text);
  font-weight: 600;
}
.control {
  display: flex;
  align-items: center;
  gap: 8px;
}
.amount {
  width: 96px;
  height: 36px;
  font-size: 14px;
  text-align: right;
}
.unit {
  width: 108px;
  height: 36px;
  font-size: 13px;
}
.unit-fixed {
  min-width: 40px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 70px;
  font-size: 13px;
}
.switch input {
  width: 18px;
  height: 18px;
  accent-color: var(--color-accent);
}
.err {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--color-danger-text);
  font-size: 12px;
}
.startup {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 8px 16px;
  margin: 0;
  font-size: 13px;
}
dt {
  color: var(--color-text-muted);
}
dd {
  display: flex;
  flex-direction: column;
  margin: 0;
  min-width: 0;
}
dd small {
  color: var(--color-text-muted);
  font-size: 11px;
}
.mono {
  font-family: var(--font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
@media (max-width: 560px) {
  .param {
    grid-template-columns: 1fr;
  }
}
</style>
