<script setup lang="ts">
defineProps<{ title: string; description?: string }>()
const titleId = `card-${Math.random().toString(36).slice(2, 9)}`
</script>

<template>
  <section class="card" :aria-labelledby="titleId">
    <header>
      <h2 :id="titleId">{{ title }}</h2>
      <p v-if="description" class="desc">{{ description }}</p>
    </header>
    <slot />
  </section>
</template>

<style scoped>
.card {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px 24px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
}
h2 {
  font-family: var(--font-display);
  font-size: 18px;
  font-weight: 600;
}
.desc {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
</style>
