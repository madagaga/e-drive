import { describeError } from '../../api/client'
import type { FsNode } from '../../api/types'
import { t } from '../../i18n/drive'
import { sortLabel } from '../../lib/driveSort'
import { opensInline } from '../../lib/fileTypes'
import { hideAction } from '../../lib/hidden'
import { exclusionState } from '../../lib/photoExclusions'
import { joinPath } from '../../lib/paths'
import { applyClick, clearSelection, focusOnly } from '../../lib/selection'
import type { SortKey } from '../../lib/sorting'
import { setPhotoExcluded, usePhotoExclusions } from '../usePhotoExclusions'
import { sortDir, sortKey } from '../usePrefs'
import { useMenu, type MenuItem } from '../useMenu'
import { pushToast } from '../useToasts'
import { allFavorite, type DialogState, type DriveContext } from './useDriveOperations'

export interface MenuActions {
  openNode: (n: FsNode) => void
  downloadNode: (n: FsNode) => void
  toggleFavorite: () => void
  toggleHidden: () => void
  startRename: () => void
  startMove: () => void
  trashSelected: () => void
  rescan: () => void
  setDialog: (d: DialogState) => void
  pickFiles: () => void
  pickFolder: () => void
}

/** The context menu (items and background), the "New" menu and the sort menu of the Drive view. */
export function useDriveMenus(
  ctx: DriveContext,
  actions: MenuActions,
  view: { spaceName: () => string; itemsEl: () => HTMLElement | null; elementOf: (id: string) => HTMLElement | null },
) {
  const { menu, openAtPoint, openBelow, close: closeMenu } = useMenu()
  const { exclusions: photoExclusions } = usePhotoExclusions()

  function writeDisabled(): boolean {
    return !ctx.canWrite.value
  }

  /** The menu entry that leaves a folder out of Photos, or puts it back (the files stay here in Drive). */
  function photosEntry(path: string, background: boolean): MenuItem {
    const state = exclusionState(photoExclusions.value, ctx.spaceId(), path)
    if (state === 'self') return { id: 'photosInclude', label: t('menu.photosInclude'), icon: 'photos', separator: true }
    if (state === 'inherited') return { id: 'photosInherited', label: t('menu.photosInherited'), icon: 'photos', disabled: true, separator: true }
    const label = background ? (path === '/' ? t('menu.photosExcludeSpace') : t('menu.photosExcludeHere')) : t('menu.photosExclude')
    return { id: 'photosExclude', label, icon: 'photos', separator: true }
  }

  /** The folder the "Photos" menu entries act on: the selected folder, else the one being listed. */
  function photosTarget(): { path: string; name: string } {
    const n = ctx.single.value
    const path = ctx.path()
    if (n?.kind === 'folder') return { path: joinPath(path, n.name), name: n.name }
    return { path, name: path === '/' ? view.spaceName() : (path.split('/').pop() ?? '') }
  }

  async function togglePhotosExclusion(excluded: boolean): Promise<void> {
    const target = photosTarget()
    try {
      await setPhotoExcluded(ctx.spaceId(), target.path, excluded)
      pushToast(excluded ? t('drive.photosExcluded', { name: target.name }) : t('drive.photosIncluded', { name: target.name }), { kind: 'success' })
    } catch (e) {
      pushToast(describeError(e), { kind: 'error' })
    }
  }

  function itemMenu(targets: FsNode[]): MenuItem[] {
    const one = targets.length === 1 ? (targets[0] as FsNode) : null
    const items: MenuItem[] = []
    if (one) {
      if (one.kind === 'folder') items.push({ id: 'open', label: t('menu.open'), icon: 'folder' })
      else if (opensInline(one.name)) {
        items.push({ id: 'open', label: t('menu.openNewTab'), icon: 'external' })
        items.push({ id: 'download', label: t('menu.download'), icon: 'download' })
      } else items.push({ id: 'download', label: t('menu.download'), icon: 'download' })
    }
    const fav = allFavorite(targets)
    items.push({
      id: 'favorite',
      label: fav ? t('common.removeFavourite') : t('common.addFavourite'),
      icon: 'star',
      separator: items.length > 0,
    })
    if (one) items.push({ id: 'share', label: t('menu.share'), icon: 'link' })
    if (one?.kind === 'file') items.push({ id: 'versions', label: t('menu.versions'), icon: 'clock' })
    items.push({ id: 'rename', label: t('menu.rename'), icon: 'pencil', hint: 'F2', disabled: writeDisabled() || !one })
    items.push({ id: 'move', label: t('menu.moveTo'), icon: 'folderMove', disabled: writeDisabled() })
    items.push({ id: 'moveSpace', label: t('menu.moveToSpace'), icon: 'folderMove', disabled: writeDisabled() })
    if (one?.kind === 'folder') items.push(photosEntry(joinPath(ctx.path(), one.name), false))
    const hiding = hideAction(targets)
    if (hiding) items.push({ id: hiding, label: hiding === 'hide' ? t('menu.hide') : t('menu.unhide'), icon: hiding === 'hide' ? 'hide' : 'eye' })
    items.push({ id: 'trash', label: t('menu.trash'), icon: 'trash', hint: t('menu.keyDelete'), danger: true, disabled: writeDisabled(), separator: true })
    return items
  }

  function backgroundMenu(): MenuItem[] {
    return [
      { id: 'newFolder', label: t('menu.newFolder'), icon: 'folderPlus', disabled: writeDisabled() },
      { id: 'upload', label: t('menu.upload'), icon: 'upload', disabled: writeDisabled() },
      { id: 'uploadFolder', label: t('menu.uploadFolder'), icon: 'upload', disabled: writeDisabled() },
      { id: 'rescan', label: t('menu.rescan'), icon: 'refresh', separator: true },
      photosEntry(ctx.path(), true),
    ]
  }

  function runAction(id: string): void {
    const one = ctx.single.value
    switch (id) {
      case 'open':
        if (one) actions.openNode(one)
        break
      case 'download':
        if (one) actions.downloadNode(one)
        break
      case 'favorite':
        actions.toggleFavorite()
        break
      case 'hide':
      case 'unhide':
        actions.toggleHidden()
        break
      case 'versions':
        if (one?.kind === 'file') actions.setDialog({ kind: 'versions', node: one })
        break
      case 'share':
        if (one) actions.setDialog({ kind: 'share', node: one })
        break
      case 'rename':
        actions.startRename()
        break
      case 'move':
        actions.startMove()
        break
      case 'moveSpace':
        if (ctx.selectedNodes.value.length > 0 && ctx.canWrite.value) actions.setDialog({ kind: 'moveSpace', items: ctx.selectedNodes.value })
        break
      case 'trash':
        actions.trashSelected()
        break
      case 'newFolder':
        actions.setDialog({ kind: 'newFolder' })
        break
      case 'upload':
        actions.pickFiles()
        break
      case 'uploadFolder':
        actions.pickFolder()
        break
      case 'rescan':
        actions.rescan()
        break
      case 'photosExclude':
        void togglePhotosExclusion(true)
        break
      case 'photosInclude':
        void togglePhotosExclusion(false)
        break
    }
  }

  function onItemMenu(node: FsNode, e: MouseEvent): void {
    if (!ctx.sel.value.ids.has(node.id)) ctx.sel.value = applyClick(ctx.sel.value, ctx.order.value, node.id)
    else ctx.sel.value = focusOnly(ctx.sel.value, node.id)
    openAtPoint(itemMenu(ctx.selectedNodes.value), e.clientX, e.clientY, runAction, view.itemsEl())
  }

  function onBackgroundMenu(e: MouseEvent): void {
    if ((e.target as HTMLElement).closest('[data-id]')) return
    e.preventDefault()
    ctx.sel.value = clearSelection()
    openAtPoint(backgroundMenu(), e.clientX, e.clientY, runAction, view.itemsEl())
  }

  async function openMenuForFocus(): Promise<void> {
    await ctx.scrollToFocus() // the focused item may be outside the rendered rows
    const id = ctx.sel.value.focus
    const el = id ? view.elementOf(id) : null
    if (!id || !el) {
      const r = view.itemsEl()?.getBoundingClientRect()
      openAtPoint(backgroundMenu(), (r?.left ?? 0) + 24, (r?.top ?? 0) + 24, runAction, view.itemsEl())
      return
    }
    if (!ctx.sel.value.ids.has(id)) ctx.sel.value = applyClick(ctx.sel.value, ctx.order.value, id)
    const r = el.getBoundingClientRect()
    openAtPoint(itemMenu(ctx.selectedNodes.value), r.left + 24, r.top + r.height / 2, runAction, view.itemsEl())
  }

  function openNewMenu(e: MouseEvent): void {
    openBelow(
      e.currentTarget as HTMLElement,
      [
        { id: 'newFolder', label: t('menu.newFolder'), icon: 'folderPlus' },
        { id: 'upload', label: t('menu.upload'), icon: 'upload' },
        { id: 'uploadFolder', label: t('menu.uploadFolder'), icon: 'upload' },
      ],
      runAction,
    )
  }

  function openSortMenu(e: MouseEvent): void {
    const keys: SortKey[] = ['name', 'size', 'mtime']
    const items: MenuItem[] = keys.map((k) => ({ id: `key:${k}`, label: sortLabel(k), checked: sortKey.value === k }))
    items.push({ id: 'dir:asc', label: t('drive.ascending'), checked: sortDir.value === 'asc', separator: true })
    items.push({ id: 'dir:desc', label: t('drive.descending'), checked: sortDir.value === 'desc' })
    openBelow(
      e.currentTarget as HTMLElement,
      items,
      (id) => {
        if (id.startsWith('key:')) sortKey.value = id.slice(4) as SortKey
        else sortDir.value = id.slice(4) as 'asc' | 'desc'
      },
      true,
    )
  }

  return { menu, closeMenu, onItemMenu, onBackgroundMenu, openMenuForFocus, openNewMenu, openSortMenu }
}
