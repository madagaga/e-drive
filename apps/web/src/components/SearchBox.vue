<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { t } from '../i18n/shell'
import { SEARCH_DEBOUNCE_MS, createDebouncer, normalizeQuery, queryParam } from '../lib/search'
import { parseRoute, searchUrl } from '../router/routes'
import { navigate, useRoute } from '../router/useRoute'
import Icon from './Icon.vue'

const { path, search } = useRoute()
const input = ref<HTMLInputElement | null>(null)
const value = ref('')

const onSearchPage = computed(() => parseRoute(path.value).name === 'search')
const routeQuery = computed(() => (onSearchPage.value ? (queryParam(search.value, 'q') ?? '') : ''))

// The box follows the URL (back/forward, links), but never rewrites what is being typed.
watch(
  [routeQuery, onSearchPage],
  ([q, onPage]) => {
    if (!onPage) value.value = ''
    else if (document.activeElement !== input.value || normalizeQuery(value.value) === '') value.value = q
  },
  { immediate: true },
)

const go = createDebouncer((q: string) => {
  // Typing refines the current search: replace the history entry instead of piling up one per pause.
  navigate(searchUrl(q), { replace: onSearchPage.value })
}, SEARCH_DEBOUNCE_MS)

function onInput(): void {
  go.call(normalizeQuery(value.value))
}

function onEnter(): void {
  go.call(normalizeQuery(value.value))
  go.flush()
}

function clear(): void {
  go.cancel()
  value.value = ''
  if (onSearchPage.value) navigate(searchUrl(''), { replace: true })
  input.value?.focus()
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Enter') {
    e.preventDefault()
    onEnter()
  } else if (e.key === 'Escape') {
    e.preventDefault()
    if (value.value !== '') clear()
    else input.value?.blur()
  }
}

/** "/" focuses the search box, unless the user is typing somewhere. */
function onGlobalKey(e: KeyboardEvent): void {
  if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return
  const t = e.target as HTMLElement | null
  if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return
  e.preventDefault()
  input.value?.focus()
  input.value?.select()
}

onMounted(() => window.addEventListener('keydown', onGlobalKey))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKey)
  go.cancel()
})
</script>

<template>
  <form class="box" role="search" @submit.prevent="onEnter">
    <Icon name="search" :size="18" class="lead" />
    <input
      ref="input"
      v-model="value"
      type="search"
      class="field"
      name="q"
      :placeholder="t('search.placeholder')"
      :aria-label="t('search.label')"
      aria-keyshortcuts="/"
      autocomplete="off"
      spellcheck="false"
      maxlength="256"
      @input="onInput"
      @keydown="onKeydown"
    />
    <button v-if="value !== ''" type="button" class="clear" :aria-label="t('search.clear')" :title="t('search.clear')" @click="clear">
      <Icon name="x" :size="16" />
    </button>
    <kbd v-else class="hint" aria-hidden="true">/</kbd>
  </form>
</template>

<style scoped>
.box {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: 10px;
  min-width: 0;
  max-width: 720px;
  height: 46px;
  padding: 0 12px 0 16px;
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  background: var(--color-surface-2);
  color: var(--color-text-muted);
  transition:
    background var(--transition),
    box-shadow var(--transition);
}
.box:focus-within {
  border-color: var(--color-accent);
  background: var(--color-surface);
  box-shadow: var(--shadow-1, 0 1px 3px rgb(0 0 0 / 12%));
  color: var(--color-text);
}
.lead {
  flex: none;
}
.field {
  flex: 1;
  min-width: 0;
  height: 100%;
  padding: 0;
  border: none;
  background: transparent;
  box-shadow: none;
  color: var(--color-text);
  font-size: 15px;
  outline: none;
  appearance: none;
}
.field::-webkit-search-cancel-button {
  display: none;
}
.clear {
  display: grid;
  flex: none;
  place-items: center;
  width: 30px;
  height: 30px;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--color-text-muted);
}
.clear:hover {
  background: var(--color-hover);
}
.hint {
  flex: none;
  min-width: 22px;
  padding: 1px 6px;
  border: 1px solid var(--color-border-ctl);
  border-radius: 6px;
  font: inherit;
  font-size: 12px;
  text-align: center;
}
@media (max-width: 820px) {
  .hint {
    display: none;
  }
}
</style>
