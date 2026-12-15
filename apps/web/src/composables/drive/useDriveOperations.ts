import { ref, type ComputedRef, type Ref, type ShallowRef } from 'vue'
import { ApiError, describeError } from '../../api/client'
import { maskNodes, unmaskNodes } from '../../api/duplicates'
import { addFavorite, createFolder, moveNode, removeFavorite, restoreTrashItem, scanSpace, trashNode } from '../../api/spaces'
import type { FsNode, TrashItem } from '../../api/types'
import { t } from '../../i18n/drive'
import { canFlagHidden, hideAction } from '../../lib/hidden'
import { BATCH_CONCURRENCY, mapLimit } from '../../lib/mapLimit'
import { applyClick, clearSelection, emptySelection, type Selection } from '../../lib/selection'
import { pushToast } from '../useToasts'
import { setSpaceStatus } from '../useSpaces'

/** What the Drive operations need to know about the folder being shown. */
export interface DriveContext {
  spaceId: () => string
  path: () => string
  canWrite: Ref<boolean>
  nodes: ShallowRef<FsNode[]>
  sel: ShallowRef<Selection>
  order: ComputedRef<string[]>
  selectedNodes: ComputedRef<FsNode[]>
  single: ComputedRef<FsNode | null>
  load: (silent?: boolean) => Promise<void>
  /** Scrolls the focused item into view; resolves once it is rendered. */
  scrollToFocus: () => Promise<void>
}

export type DialogState =
  | { kind: 'newFolder' }
  | { kind: 'rename'; node: FsNode }
  | { kind: 'move'; items: FsNode[] }
  | { kind: 'moveSpace'; items: FsNode[] }
  | { kind: 'versions'; node: FsNode }
  | { kind: 'share'; node: FsNode }
  | null

/** True when every target is a favourite: the action then removes them instead of adding. */
export function allFavorite(targets: readonly FsNode[]): boolean {
  return targets.length > 0 && targets.every((n) => n.favorite)
}

/** Sets or clears the hidden flag of the nodes, 1000 at a time (the most the API takes). */
async function setHidden(spaceId: string, nodes: readonly FsNode[], hide: boolean): Promise<void> {
  const refs = nodes.map((n) => ({ space_id: spaceId, node_id: n.id }))
  for (let i = 0; i < refs.length; i += 1000) {
    const chunk = refs.slice(i, i + 1000)
    await (hide ? maskNodes(chunk) : unmaskNodes(chunk))
  }
}

/** The actions on the selection (favourite, rename, move, trash, new folder, rescan) and the dialog that asks for them. */
export function useDriveOperations(ctx: DriveContext) {
  const dialog = ref<DialogState>(null)
  const scanning = ref(false)

  async function toggleFavorite(): Promise<void> {
    const spaceId = ctx.spaceId()
    const targets = ctx.selectedNodes.value
    if (targets.length === 0) return
    const add = !allFavorite(targets)
    const changed = new Set<string>()
    let firstError: unknown = null
    const todo = targets.filter((n) => n.favorite !== add)
    const results = await mapLimit(todo, BATCH_CONCURRENCY, (n) => (add ? addFavorite(spaceId, n.id) : removeFavorite(spaceId, n.id)))
    results.forEach((r, i) => {
      if (r.status === 'fulfilled') changed.add(todo[i]!.id)
      else firstError ??= r.reason
    })
    if (changed.size > 0) ctx.nodes.value = ctx.nodes.value.map((n) => (changed.has(n.id) ? { ...n, favorite: add } : n))
    if (firstError !== null) pushToast(describeError(firstError), { kind: 'error' })
    else if (changed.size > 0) {
      pushToast(add ? t('drive.favAdded', { count: changed.size }) : t('drive.favRemoved'))
    }
  }

  /** Hides the selection, or shows it again when it is all hidden. The files stay where they are; Undo reverts it. */
  async function toggleHidden(): Promise<void> {
    const action = hideAction(ctx.selectedNodes.value)
    if (!action) return
    const hide = action === 'hide'
    const spaceId = ctx.spaceId()
    const targets = ctx.selectedNodes.value.filter((n) => canFlagHidden(n) && (n.hidden === true) === !hide)
    if (targets.length === 0) return
    try {
      await setHidden(spaceId, targets, hide)
    } catch (e) {
      pushToast(describeError(e), { kind: 'error' })
      return
    }
    ctx.sel.value = clearSelection()
    await ctx.load(true)
    const undo = async (): Promise<void> => {
      try {
        await setHidden(spaceId, targets, !hide)
      } catch (e) {
        pushToast(describeError(e), { kind: 'error' })
        return
      }
      if (ctx.spaceId() === spaceId) await ctx.load(true)
    }
    const first = targets[0]?.name ?? ''
    const message = hide
      ? targets.length === 1 ? t('drive.hidden', { name: first }) : t('drive.hiddenMany', { count: targets.length })
      : targets.length === 1 ? t('drive.unhidden', { name: first }) : t('drive.unhiddenMany', { count: targets.length })
    pushToast(message, { timeout: 10_000, action: { label: t('common.undo'), run: undo } })
  }

  function startRename(): void {
    const n = ctx.single.value
    if (n && ctx.canWrite.value) dialog.value = { kind: 'rename', node: n }
  }

  function startMove(): void {
    if (ctx.selectedNodes.value.length > 0 && ctx.canWrite.value) dialog.value = { kind: 'move', items: ctx.selectedNodes.value }
  }

  async function doNewFolder(name: string): Promise<void> {
    const created = await createFolder(ctx.spaceId(), ctx.path(), name)
    await ctx.load(true)
    ctx.sel.value = applyClick(emptySelection, ctx.order.value, created.id)
    void ctx.scrollToFocus()
  }

  async function doRename(node: FsNode, name: string): Promise<void> {
    const renamed = await moveNode(ctx.spaceId(), { path: node.path, name })
    await ctx.load(true)
    ctx.sel.value = applyClick(emptySelection, ctx.order.value, renamed.id)
    void ctx.scrollToFocus()
  }

  async function doMove(items: FsNode[], destination: string): Promise<void> {
    let moved = 0
    let firstError: unknown = null
    const spaceId = ctx.spaceId()
    const results = await mapLimit(items, BATCH_CONCURRENCY, (n) => moveNode(spaceId, { path: n.path, parent_path: destination }))
    for (const r of results) {
      if (r.status === 'fulfilled') moved++
      else firstError ??= r.reason
    }
    await ctx.load(true)
    if (moved > 0) {
      pushToast(t('drive.moved', { count: moved, destination }), { kind: 'success' })
    }
    // Stay in the dialog when nothing could be moved; otherwise report the rest and close.
    if (firstError !== null) {
      if (moved === 0) throw firstError
      pushToast(t('drive.moveFailed', { count: items.length - moved, error: describeError(firstError) }), { kind: 'error' })
    }
  }

  async function trashSelected(): Promise<void> {
    const targets = ctx.selectedNodes.value
    if (targets.length === 0 || !ctx.canWrite.value) return
    const spaceId = ctx.spaceId()
    const trashed: TrashItem[] = []
    let firstError: unknown = null
    const results = await mapLimit(targets, BATCH_CONCURRENCY, (n) => trashNode(spaceId, n.path))
    for (const r of results) {
      if (r.status === 'fulfilled') trashed.push(r.value)
      else firstError ??= r.reason
    }
    ctx.sel.value = clearSelection()
    await ctx.load(true)
    if (trashed.length > 0) {
      pushToast(trashed.length === 1 ? t('drive.trashed', { name: trashed[0]?.name ?? '' }) : t('drive.trashedMany', { count: trashed.length }), {
        timeout: 10_000,
        action: { label: t('common.undo'), run: () => undoTrash(spaceId, trashed) },
      })
    }
    if (firstError !== null) {
      pushToast(t('drive.trashFailed', { count: targets.length - trashed.length, error: describeError(firstError) }), {
        kind: 'error',
      })
    }
  }

  async function undoTrash(spaceId: string, items: TrashItem[]): Promise<void> {
    let restored = 0
    let firstError: unknown = null
    for (const trashedItem of items) {
      try {
        await restoreTrashItem(spaceId, trashedItem.id)
        restored++
      } catch (e) {
        firstError ??= e
      }
    }
    if (ctx.spaceId() === spaceId) await ctx.load(true)
    if (firstError !== null) pushToast(t('drive.restoreFailed', { error: describeError(firstError) }), { kind: 'error' })
    else pushToast(t('drive.restored', { count: restored }), { kind: 'success' })
  }

  async function rescan(): Promise<void> {
    if (scanning.value) return
    scanning.value = true
    const spaceId = ctx.spaceId()
    try {
      const st = await scanSpace(spaceId, ctx.path(), true)
      const changes = st.added + st.updated + st.removed + st.moved
      pushToast(
        changes === 0 ? t('drive.scanNoChange') : t('drive.scanDone', { added: st.added, updated: st.updated, removed: st.removed }),
        { kind: 'success' },
      )
      await ctx.load(true)
    } catch (e) {
      pushToast(describeError(e), { kind: 'error' })
      if (e instanceof ApiError && e.code === 'offline') setSpaceStatus(spaceId, 'offline')
    } finally {
      scanning.value = false
    }
  }

  return { dialog, scanning, toggleFavorite, toggleHidden, startRename, startMove, doNewFolder, doRename, doMove, trashSelected, rescan }
}
