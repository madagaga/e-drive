<script setup lang="ts">
import { ref } from 'vue'
import type { ConflictChoice } from '../lib/conflicts'
import { t } from '../i18n/dialogs'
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
  <AppDialog :title="t('conflict.title')" @close="answer('cancel')">
    <p class="msg">{{ t('conflict.exists', { name }) }}</p>
    <p class="note">{{ t('conflict.note') }}</p>
    <label v-if="remaining > 1" class="all">
      <input v-model="all" type="checkbox" />
      <span>{{ t('conflict.all', { count: remaining }) }}</span>
    </label>
    <template #footer>
      <button type="button" class="btn" @click="answer('cancel')">{{ t('conflict.cancel') }}</button>
      <button type="button" class="btn" @click="answer('keep')">{{ t('conflict.keepBoth') }}</button>
      <button type="button" class="btn btn-primary" autofocus @click="answer('replace')">{{ t('conflict.replace') }}</button>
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
