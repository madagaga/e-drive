<script setup lang="ts">
import qrcode from 'qrcode-generator'
import { computed } from 'vue'

// Renders `value` as an SVG QR code (one path for all dark modules, no inline style needed).
const props = defineProps<{ value: string; label: string }>()

const QUIET = 4

const model = computed(() => {
  const qr = qrcode(0, 'M') // type 0: smallest version that fits
  qr.addData(props.value, 'Byte')
  qr.make()
  const n = qr.getModuleCount()
  let d = ''
  for (let r = 0; r < n; r++) {
    let c = 0
    while (c < n) {
      if (!qr.isDark(r, c)) {
        c++
        continue
      }
      const start = c
      while (c < n && qr.isDark(r, c)) c++
      d += `M${start + QUIET} ${r + QUIET}h${c - start}v1h${-(c - start)}z`
    }
  }
  return { d, size: n + QUIET * 2 }
})
</script>

<template>
  <svg
    class="qr"
    :viewBox="`0 0 ${model.size} ${model.size}`"
    role="img"
    :aria-label="label"
    shape-rendering="crispEdges"
  >
    <rect width="100%" height="100%" fill="#ffffff" />
    <path :d="model.d" fill="#000000" />
  </svg>
</template>

<style scoped>
.qr {
  display: block;
  width: 100%;
  height: auto;
  border-radius: var(--radius);
}
</style>
