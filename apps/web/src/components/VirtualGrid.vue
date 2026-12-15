<script setup lang="ts" generic="T">
import { computed } from 'vue'
import { useVirtualRange } from '../composables/useVirtualRange'

// Renders only the rows of a long grid (or list, with one column) that are in view in the `scroller`, plus a few
// more each side. Rows have a fixed height; the number of columns follows the width. The component keeps the full
// height of the content, so the scroller scrolls as if everything were there.

const props = withDefaults(
  defineProps<{
    items: readonly T[]
    /** Stable key of an item. */
    itemKey: (item: T) => string
    /** The scrolling ancestor, whose viewport decides what is visible. */
    scroller: HTMLElement | null
    rowHeight: number
    gap?: number
    /** Columns are as many as fit with at least this width each. */
    minColWidth?: number
    /** A fixed number of columns; 1 makes a list. */
    columns?: number
    /** Rows rendered beyond the viewport on each side. */
    overscan?: number
    /** Height of a sticky header covering the top of the scroller. */
    stickyTop?: number
    /** Space above the first row that is revealed together with it (a section heading). */
    leadIn?: number
  }>(),
  { gap: 0, minColWidth: 0, columns: undefined, overscan: 3, stickyTop: 0, leadIn: 0 },
)

defineSlots<{ item(props: { item: T; index: number }): unknown }>()

const { root, columns: colCount, range, visibleRows, scrollToIndex, measure } = useVirtualRange({
  count: () => props.items.length,
  rowHeight: () => props.rowHeight,
  gap: () => props.gap,
  minColWidth: () => props.minColWidth,
  columns: () => props.columns,
  overscan: () => props.overscan,
  scroller: () => props.scroller,
  stickyTop: () => props.stickyTop,
  leadIn: () => props.leadIn,
})

const visible = computed(() => props.items.slice(range.value.start, range.value.end))

defineExpose({ columns: colCount, range, visibleRows, scrollToIndex, measure })
</script>

<template>
  <div :ref="(el) => (root = el as HTMLElement | null)" class="vg" role="presentation" :style="{ paddingTop: `${range.padTop}px`, paddingBottom: `${range.padBottom}px` }">
    <div
      class="vg-rows"
      role="presentation"
      :style="{ gridTemplateColumns: `repeat(${colCount}, minmax(0, 1fr))`, gridAutoRows: `${rowHeight}px`, gap: `${gap}px` }"
    >
      <template v-for="(item, i) in visible" :key="itemKey(item)">
        <slot name="item" :item="item" :index="range.start + i" />
      </template>
    </div>
  </div>
</template>

<style scoped>
.vg {
  box-sizing: border-box;
}
.vg-rows {
  display: grid;
}
</style>

