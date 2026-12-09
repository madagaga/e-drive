<script setup lang="ts">
import { ref, watchEffect } from 'vue'
import type { Space } from '../api/types'
import CreateSpaceDialog from '../components/CreateSpaceDialog.vue'
import Icon from '../components/Icon.vue'
import { preferredSpaceId, useSpaces } from '../composables/useSpaces'
import { driveUrl } from '../router/routes'
import { navigate } from '../router/useRoute'

const creating = ref(false)
const { spaces, loaded, loadError, loadSpaces } = useSpaces()

function onCreated(space: Space): void {
  navigate(driveUrl(space.id))
}

// Land on the last visited space (or the first one).
watchEffect(() => {
  if (!loaded.value) return
  const id = preferredSpaceId()
  if (id) navigate(driveUrl(id), { replace: true })
})
</script>

<template>
  <section class="home">
    <template v-if="!loaded">
      <Icon name="refresh" :size="28" class="spin" />
      <p aria-busy="true">Loading…</p>
    </template>
    <template v-else-if="loadError && spaces.length === 0">
      <Icon name="alert" :size="36" />
      <p class="big">Could not load your spaces</p>
      <p>{{ loadError }}</p>
      <button type="button" class="btn" @click="loadSpaces">Try again</button>
    </template>
    <template v-else-if="spaces.length === 0">
      <Icon name="drive" :size="44" />
      <p class="big">No spaces yet</p>
      <p>A space adopts an existing folder of the server data directory, as it is.</p>
      <button type="button" class="btn btn-primary" @click="creating = true">
        <Icon name="plus" :size="16" />Add a space
      </button>
    </template>
    <CreateSpaceDialog v-if="creating" @close="creating = false" @created="onCreated" />
  </section>
</template>

<style scoped>
.home {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 100%;
  padding: 24px;
  color: var(--color-text-muted);
  text-align: center;
}
.home p {
  margin: 0;
}
.big {
  color: var(--color-text);
  font-size: 18px;
  font-weight: 600;
}
.btn {
  margin-top: 8px;
}
</style>
