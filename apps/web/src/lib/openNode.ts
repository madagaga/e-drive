import { fileUrl } from '../api/spaces'
import type { FsNode } from '../api/types'
import { driveUrl } from '../router/routes'
import { navigate } from '../router/useRoute'
import { opensInline } from './fileTypes'

type OpenTarget = Pick<FsNode, 'kind' | 'name' | 'path'>

/** Starts a download of a file (attachment). */
export function downloadNode(spaceId: string, n: OpenTarget): void {
  const a = document.createElement('a')
  a.href = fileUrl(spaceId, n.path)
  a.download = n.name
  document.body.appendChild(a)
  a.click()
  a.remove()
}

/** Opens a folder, shows a viewable file in a new tab, or downloads any other file. */
export function openNode(spaceId: string, n: OpenTarget): void {
  if (n.kind === 'folder') {
    navigate(driveUrl(spaceId, n.path))
  } else if (opensInline(n.name)) {
    window.open(fileUrl(spaceId, n.path, true), '_blank', 'noopener')
  } else {
    downloadNode(spaceId, n)
  }
}
