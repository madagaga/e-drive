<script setup lang="ts">
// Title and one-line description at the top of a settings tab.
defineProps<{ title: string; description: string }>()
</script>

<template>
  <header class="tab-head">
    <h2>{{ title }}</h2>
    <p>{{ description }}</p>
  </header>
</template>

<style scoped>
.tab-head {
  margin-bottom: 4px;
}
h2 {
  font-family: var(--font-display);
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.01em;
}
p {
  margin: 4px 0 0;
  color: var(--color-text-muted);
  font-size: 13px;
  line-height: 1.5;
}
</style>
