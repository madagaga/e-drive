<script setup lang="ts">
import { t } from '../../i18n/install'
import AppDialog from '../AppDialog.vue'
import QrCode from '../QrCode.vue'

const emit = defineEmits<{ close: [] }>()

// The address the owner uses is the one the phone must reach, reverse proxy included.
const url = `${window.location.origin}/install`
</script>

<template>
  <AppDialog :title="t('dialog.title')" @close="emit('close')">
    <div class="stack">
      <p class="muted">{{ t('dialog.scan') }}</p>
      <div class="qr"><QrCode :value="url" :label="t('dialog.qrLabel')" /></div>
      <p class="muted center"><a :href="url" target="_blank" rel="noopener">{{ url }}</a></p>
    </div>
    <template #footer>
      <button type="button" class="btn btn-primary" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.qr {
  align-self: center;
  width: min(260px, 100%);
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.center {
  text-align: center;
  word-break: break-all;
}
</style>
