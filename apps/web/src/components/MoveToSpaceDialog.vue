<script setup lang="ts">
import { computed, ref } from 'vue'
import { startMoveJob } from '../api/moves'
import type { FsNode } from '../api/types'
import { trackMoveJob } from '../composables/useMoveJobs'
import { useSpaces } from '../composables/useSpaces'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/dialogs'
import AppDialog from './AppDialog.vue'
import MoveDialog from './MoveDialog.vue'

// "Move to another space...": first the destination space, then the folder (the usual folder picker). The move itself
// is a background job on the server; it is followed by `trackMoveJob`, which outlives this dialog.
const props = defineProps<{
  /** Source space. */
  spaceId: string
  items: FsNode[]
  /** Offer the source space too (the inbox sorts into any space, its own included). */
  includeCurrent?: boolean
  /** What to do with the chosen destination instead of starting a move job (the inbox accepts the entry itself). */
  action?: (destSpaceId: string, destSpaceName: string, destination: string) => Promise<void>
}>()
const emit = defineEmits<{ close: []; started: [] }>()

const { spaces } = useSpaces()
const targets = computed(() => spaces.value.filter((s) => (props.includeCurrent || s.id !== props.spaceId) && s.status === 'active' && !s.read_only))
const chosen = ref(targets.value.find((s) => s.id === props.spaceId)?.id ?? targets.value[0]?.id ?? '')
const stage = ref<'space' | 'folder'>('space')
const target = computed(() => targets.value.find((s) => s.id === chosen.value))

async function move(destination: string): Promise<void> {
  const dest = target.value
  if (!dest) return
  if (props.action) {
    await props.action(dest.id, dest.name, destination)
    return
  }
  const job = await startMoveJob({
    space_id: props.spaceId,
    paths: props.items.map((i) => i.path),
    dest_space_id: dest.id,
    dest_path: destination,
  })
  pushToast(t('moveSpace.started', { space: dest.name }), { kind: 'info' })
  trackMoveJob(job, dest.name)
  emit('started')
}
</script>

<template>
  <MoveDialog
    v-if="stage === 'folder' && target"
    :space-id="target.id"
    :space-name="target.name"
    :items="items"
    start="/"
    cross-space
    :action="move"
    @close="emit('close')"
  />
  <AppDialog v-else :title="t('moveSpace.title')" @close="emit('close')">
    <p v-if="targets.length === 0" class="note">{{ t('moveSpace.none') }}</p>
    <template v-else>
      <p class="note">{{ t('moveSpace.note') }}</p>
      <div class="field">
        <label for="move-space">{{ t('moveSpace.pick') }}</label>
        <select id="move-space" v-model="chosen" class="input">
          <option v-for="s in targets" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
      </div>
    </template>
    <template #footer>
      <button type="button" class="btn" @click="emit('close')">{{ t('move.cancel') }}</button>
      <button type="button" class="btn btn-primary" :disabled="!target" @click="stage = 'folder'">{{ t('moveSpace.next') }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.note {
  margin: 0 0 12px;
  color: var(--color-text-muted);
  font-size: 13px;
}
</style>
