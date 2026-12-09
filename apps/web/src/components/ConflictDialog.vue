<script setup lang="ts">
import { ref } from 'vue'
import type { ConflictChoice } from '../lib/conflicts'
import AppDialog from './AppDialog.vue'

// Asks what to do with an upload whose name is already taken by a file of the folder.
// `remaining` counts the conflicts left (this one included): "Apply to all" only shows when there are more.
const props = defineProps<{ name: string; remaining: number }>()
const emit = defineEmits<{ answer: [choice: ConflictChoice, all: boolean] }>()

const all = ref(false)

function answer(choice: ConflictChoice): void {
  emit('answer', choice, props.remaining > 1 && all.value)
}
</script>

<template>
  <AppDialog title="File already exists" @close="answer('cancel')">
    <p class="msg">“{{ name }}” already exists in this folder.</p>
    <p class="note">
      Replace keeps the current content as a previous version (see Versions in the file menu). Keep both uploads the new
      file under another name. Cancel skips this file.
    </p>
    <label v-if="remaining > 1" class="all">
      <input v-model="all" type="checkbox" />
      <span>Apply to all ({{ remaining }} files)</span>
    </label>
    <template #footer>
      <button type="button" class="btn" @click="answer('cancel')">Cancel</button>
      <button type="button" class="btn" @click="answer('keep')">Keep both</button>
      <button type="button" class="btn btn-primary" autofocus @click="answer('replace')">Replace</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.msg {
  margin: 0;
  font-size: 14px;
  overflow-wrap: anywhere;
}
.note {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.all {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
</style>
