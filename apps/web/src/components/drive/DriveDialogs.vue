<script setup lang="ts">
import type { FsNode } from '../../api/types'
import type { DialogState } from '../../composables/drive/useDriveOperations'
import type { PendingConflict } from '../../composables/drive/useDriveUpload'
import { t } from '../../i18n/drive'
import ConflictDialog from '../ConflictDialog.vue'
import MoveDialog from '../MoveDialog.vue'
import MoveToSpaceDialog from '../MoveToSpaceDialog.vue'
import NameDialog from '../NameDialog.vue'
import ShareLinkDialog from '../ShareLinkDialog.vue'
import VersionsDialog from '../VersionsDialog.vue'

// Hosts the dialogs of the Drive view: the one chosen by `dialog`, and the upload "already exists" question.

defineProps<{
  dialog: DialogState
  conflict: PendingConflict | null
  spaceId: string
  spaceName: string
  path: string
  canWrite: boolean
  newFolder: (name: string) => Promise<void>
  rename: (node: FsNode, name: string) => Promise<void>
  move: (items: FsNode[], destination: string) => Promise<void>
}>()

const emit = defineEmits<{ close: []; changed: [] }>()
</script>

<template>
  <NameDialog
    v-if="dialog?.kind === 'newFolder'"
    :title="t('drive.newFolder')"
    :label="t('drive.folderName')"
    :confirm="t('drive.create')"
    :action="newFolder"
    @close="emit('close')"
  />
  <NameDialog
    v-else-if="dialog?.kind === 'rename'"
    :key="dialog.node.id"
    :title="t('drive.rename')"
    :label="t('drive.newName')"
    :confirm="t('drive.rename')"
    :initial="dialog.node.name"
    :action="(name) => rename((dialog as { node: FsNode }).node, name)"
    @close="emit('close')"
  />
  <VersionsDialog
    v-else-if="dialog?.kind === 'versions'"
    :key="dialog.node.id"
    :space-id="spaceId"
    :node="dialog.node"
    :can-write="canWrite"
    @changed="emit('changed')"
    @close="emit('close')"
  />
  <ShareLinkDialog v-else-if="dialog?.kind === 'share'" :key="dialog.node.id" :space-id="spaceId" :node="dialog.node" @close="emit('close')" />
  <MoveDialog
    v-else-if="dialog?.kind === 'move'"
    :space-id="spaceId"
    :space-name="spaceName"
    :items="dialog.items"
    :start="path"
    :action="(dest) => move((dialog as { items: FsNode[] }).items, dest)"
    @close="emit('close')"
  />
  <MoveToSpaceDialog
    v-else-if="dialog?.kind === 'moveSpace'"
    :space-id="spaceId"
    :items="dialog.items"
    @close="emit('close')"
    @started="emit('changed')"
  />
  <ConflictDialog
    v-if="conflict"
    :name="conflict.name"
    :remaining="conflict.remaining"
    @answer="(choice, all) => conflict?.resolve({ choice, all })"
  />
</template>
