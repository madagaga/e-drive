// Types of the API: aliases of the schemas generated from api/openapi.yaml (see schema.ts), plus a few unions of the
// hand-written client. A mismatch with the spec fails the type check.
import type { Schemas } from './schema'


export type VersionInfo = Schemas['Version']

export type AuthState = Schemas['AuthState']

export type SetupStartResponse = Schemas['SetupStartResponse']

export type SetupFinishResponse = Schemas['SetupFinishResponse']

export type LoginRequest = Schemas['LoginRequest']

export type SpaceStatus = 'active' | 'suspended' | 'offline'

export type Space = Schemas['Space']

export type CreateSpaceRequest = Schemas['CreateSpaceRequest']

export type NodeKind = 'file' | 'folder'

/** Media metadata and thumbnail state of an image or a video (listings only; absent or null otherwise). */
export type MediaInfo = Schemas['Media']

export type FsNode = Schemas['Node']

export interface ListNodesResponse {
  path: string
  items: FsNode[]
  space_status: SpaceStatus
  refreshed: boolean
}

export interface MoveNodeRequest {
  path: string
  name?: string
  parent_path?: string
  allow_case_collision?: boolean
}

export type TrashItem = Schemas['TrashItem']

/** A previous content of a file (the current one is the file itself). */
export type FileVersion = Schemas['FileVersion']

export type ScanStats = Schemas['ScanStats']

export type ScanStatus = Schemas['ScanStatus']

/** One result of a search or one favourite, with the space it lives in. */
export type SearchHit = Schemas['SearchHit']

/** Filter on the type of the results of a search. */
export type SearchKind = 'documents' | 'images' | 'videos' | 'folders' | 'media'

/** A space that was not queried (offline, suspended) or could not be read (error). */
export type SkippedSpace = Schemas['SkippedSpace']

export type InboxSuggestion = Schemas['InboxSuggestion']

/** A file, or a subfolder (a unit), of the receiving folder that waits to be sorted. */
export type InboxItem = Schemas['InboxItem']

export type InboxResult = Schemas['InboxResult']

/** What accepting an entry did: it moved inside its space (`node`) or is being moved to another space (`job`). */
export type InboxAcceptResult = Schemas['InboxAcceptResult']

/** The setting of the receiving folder ("To sort") and its state. */
export type ReceivingFolder = Schemas['ReceivingFolder']

export type SearchResult = Schemas['SearchResult']

/** An image or video of the photo timeline: its media metadata (so it can feed NodeThumb) and where it lives. */
export type PhotoItem = Schemas['Photo']

/** A picture close to another one, with the Hamming distance of their perceptual hashes (0 = visually identical). */
export interface SimilarPhoto extends PhotoItem {
  distance: number
}

export type SimilarResult = Schemas['SimilarPhotos']

export type PhotosPage = Schemas['PhotosPage']

export interface PhotoMonthCount {
  year: number
  /** 1-12 */
  month: number
  count: number
}

export type PhotosSummary = Schemas['PhotosSummary']

export type AccountSession = Schemas['Session']

export type Device = Schemas['Device']

export type DevicePairing = Schemas['DevicePairing']

export type DevicePairingStart = Schemas['DevicePairingStart']

/** The Android app the instance offers (public). */
export type AndroidApp = Schemas['AndroidApp']

export type LinkStatus = 'active' | 'expired' | 'revoked' | 'exhausted' | 'broken' | 'consumed'

/** What an e-drive that claims a link may do. */
export type LinkRole = 'viewer' | 'editor'

/** A public link. `token` and `url` are only present in the answer that creates the link or replaces its token. */
export type ShareLink = Schemas['ShareLink']

export interface ShareLinkList {
  items: ShareLink[]
  /** Longest validity of a link, in days. */
  max_days: number
}

export type AuditEvent = Schemas['AuditEvent']

export interface AuditPage {
  items: AuditEvent[]
  /** Pass as `before` to get the next page; null on the last one. */
  next_before: number | null
}

export type TotpEnrolStart = Schemas['TotpEnrolStartResponse']

/** Details of an image or video for the lightbox: what the listings leave out (camera, folder, albums). */
export type MediaDetail = Schemas['MediaDetail']

/** A folder that directly contains photos or videos: a folder album. */
export type FolderAlbum = Schemas['FolderAlbum']

export interface FolderAlbumsResult {
  items: FolderAlbum[]
  skipped_spaces: SkippedSpace[]
}

/** A camera (make and model) of the library, with the number of media it took. */
export interface PhotoCamera {
  name: string
  count: number
}

export interface PhotoCamerasResult {
  items: PhotoCamera[]
  skipped_spaces: SkippedSpace[]
}

/** A folder (or, with path "/", a whole space) that the owner left out of Photos. */
export interface PhotoExclusion {
  space_id: string
  space_name: string
  /** Logical path of the folder, "/" for the whole space. */
  path: string
}

export interface PhotoExclusionsResult {
  items: PhotoExclusion[]
  /** Folder names that are always left out (caches of applications and of the system). */
  defaults: string[]
  skipped_spaces: SkippedSpace[]
}

/** A virtual album: a named, ordered selection of photos from any space. */
export type Album = Schemas['Album']

export type AlbumView = Schemas['AlbumView']

/** A file of a space, as album requests name it. */
export type NodeRef = Schemas['NodeRef']
/** Destination of "apply as folder": a folder of a space (without leading slash; "" is the root). */
export type AlbumApplyRequest = Schemas['AlbumApplyRequest']

export type AlbumApplyPreview = Schemas['AlbumApplyPreview']

export type AlbumApplyJob = Schemas['AlbumApplyJob']

export type AlbumApplied = Schemas['AlbumApplied']

export type AlbumApplyState = Schemas['AlbumApplyState']

export type AlbumApplyUndo = Schemas['AlbumApplyUndo']
