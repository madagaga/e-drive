// TODO: generate from api/openapi.yaml. Hand-written subset of its schemas.

export interface VersionInfo {
  version: string
  instance_id: string
}

export interface AuthState {
  authenticated: boolean
  setup_required: boolean
}

export interface SetupStartResponse {
  setup_id: string
  totp_secret: string
  otpauth_uri: string
}

export interface SetupFinishResponse {
  recovery_codes: string[]
}

export interface LoginRequest {
  password: string
  totp_code?: string
  recovery_code?: string
}

export type SpaceStatus = 'active' | 'suspended' | 'offline'

export interface Space {
  id: string
  name: string
  driver: 'local'
  root: string
  layout: 'native'
  read_only: boolean
  /** Why the space is read-only: its disk is mounted read-only, or the user chose it. */
  read_only_reason: 'mount' | 'user' | null
  status: SpaceStatus
  last_scan_at: string | null
  scan_interval: string
  created_at: string
}

export interface CreateSpaceRequest {
  name: string
  root: string
}

export type NodeKind = 'file' | 'folder'

/** Media metadata and thumbnail state of an image or a video (listings only; absent or null otherwise). */
export interface MediaInfo {
  kind: 'image' | 'video'
  mime: string
  /** Capture time, null until the file has been processed. taken_source is exif, sidecar (Takeout metadata), file or upload. */
  taken_at: string | null
  taken_source: 'exif' | 'sidecar' | 'file' | 'upload' | null
  /** Displayed size in pixels, orientation and rotation applied; null when unknown. */
  width: number | null
  height: number | null
  duration_ms: number | null
  has_thumb: boolean
  thumb_status: 'pending' | 'done' | 'failed' | 'unsupported'
  /** Identifies the thumbnail content (rotation included): pass it to thumbUrl() so the browser can cache it for good. */
  thumb_key: string | null
  /** The user's rotation in degrees clockwise: 0, 90, 180 or 270. */
  rotation: number
  /** Live Photo: node id (same space) of the video that goes with this still; absent or null otherwise. */
  live_video?: string | null
  /** Video codec as a four-character code (avc1, hvc1, av01...); absent or null when unknown. */
  codec?: string | null
  /** True when the thumbnail comes from a preview embedded in the file (raw, HEIC), not from a full decode. */
  thumb_from_preview?: boolean
}

export interface FsNode {
  id: string
  name: string
  path: string
  kind: NodeKind
  size: number
  mtime: string
  /** Accurate in listings, search results and favourites; always false in mutation responses. */
  favorite: boolean
  media?: MediaInfo | null
}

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

export interface TrashItem {
  id: string
  node_id: string
  original_path: string
  name: string
  is_dir: boolean
  size: number
  trashed_at: string
  purge_after: string
}

/** A previous content of a file (the current one is the file itself). */
export interface FileVersion {
  version_no: number
  size: number
  created_at: string
}

export interface ScanStats {
  added: number
  updated: number
  removed: number
  missing: number
  moved: number
  unchanged: number
  pending: number
  duration_ms: number
}

export interface ScanStatus {
  running: boolean
  path: string | null
  recursive: boolean | null
  started_at: string | null
  last_result: (ScanStats & { path: string; recursive: boolean; finished_at: string }) | null
  last_error: string | null
}

/** One result of a search or one favourite, with the space it lives in. */
export interface SearchHit {
  space_id: string
  space_name: string
  /** Folder that contains the node (/ for the root of the space). */
  parent_path: string
  node: FsNode
  /** What matched: the name, or the text of the document (absent on favourites). */
  match?: 'name' | 'content'
  /**
   * For a content match: a piece of the text, with the matching words between U+0002 and U+0003.
   * Plain text, never HTML: render it with snippetParts().
   */
  snippet?: string
}

/** Filter on the type of the results of a search. */
export type SearchKind = 'documents' | 'images' | 'videos' | 'folders'

/** A space that was not queried (offline, suspended) or could not be read (error). */
export interface SkippedSpace {
  id: string
  name: string
  status: string
}

export type InboxSource = 'upload' | 'scan'

export interface InboxSuggestion {
  /** Existing folder of the space. */
  path: string
  /** English text; `reason_code` and `reason_params` are its translatable form (absent from an older server). */
  reason: string
  reason_code?: string
  reason_params?: Record<string, unknown>
}

/** A file of the root of a space that waits to be sorted. */
export interface InboxItem {
  space_id: string
  space_name: string
  /** The space refuses changes: the item cannot be sorted. */
  read_only: boolean
  node: FsNode
  source: InboxSource
  added_at: string
  suggestion: InboxSuggestion | null
}

export interface InboxResult {
  items: InboxItem[]
  count: number
  skipped_spaces: SkippedSpace[]
}

export interface SearchResult {
  query?: string
  items: SearchHit[]
  skipped_spaces: SkippedSpace[]
}

/** An image or video of the photo timeline: its media metadata (so it can feed NodeThumb) and where it lives. */
export interface PhotoItem extends MediaInfo {
  space_id: string
  /** Node id. */
  id: string
  name: string
  /** Path of the file in its space. */
  path: string
  /** Capture time (always known in the timeline). */
  taken_at: string
  favorite: boolean
}

/** A picture close to another one, with the Hamming distance of their perceptual hashes (0 = visually identical). */
export interface SimilarPhoto extends PhotoItem {
  distance: number
}

export interface SimilarResult {
  items: SimilarPhoto[]
  /** True while the picture has no perceptual hash yet (it is still being processed). */
  pending: boolean
  skipped_spaces: SkippedSpace[]
}

export interface PhotosPage {
  items: PhotoItem[]
  /** Pass it as the next cursor; null on the last page. */
  next_cursor: string | null
  skipped_spaces: SkippedSpace[]
}

export interface PhotoMonthCount {
  year: number
  /** 1-12 */
  month: number
  count: number
}

export interface PhotosSummary {
  months: PhotoMonthCount[]
  total: number
  /** Media whose metadata is not extracted yet (not in the timeline). */
  indexing: number
  /** Media of the timeline that only wait for their thumbnail. */
  thumbnails_pending: number
  /** indexing + thumbnails_pending. */
  pending: number
  skipped_spaces: SkippedSpace[]
}

export interface AccountSession {
  id: string
  label: string
  user_agent: string
  ip: string
  created_at: string
  last_seen_at: string
  expires_at: string
  current: boolean
}

export type LinkStatus = 'active' | 'expired' | 'revoked' | 'exhausted' | 'broken' | 'consumed'

/** What an e-drive that claims a link may do. */
export type LinkRole = 'viewer' | 'editor'

/** A public link. `token` and `url` are only present in the answer that creates the link or replaces its token. */
export interface ShareLink {
  id: string
  space_id: string
  node_id: string
  kind: 'file' | 'folder'
  name: string
  /** Current path of the target ("" when it no longer exists). */
  path: string
  status: LinkStatus
  has_password: boolean
  /** 0 = unlimited. */
  max_downloads: number
  downloads: number
  allow_download: boolean
  /** Another e-drive may claim the link (paste it in its Import view); the link is then consumed. */
  allow_federation: boolean
  role: LinkRole
  /** When another e-drive consumed the link. */
  claimed_at: string | null
  expires_at: string
  created_at: string
  last_access_at: string | null
  revoked_at: string | null
  token?: string
  url?: string
}

export interface ShareLinkList {
  items: ShareLink[]
  /** Longest validity of a link, in days. */
  max_days: number
}

export interface AuditEvent {
  id: number
  at: string
  /** "owner", "system", "anonymous" or "link:<id>". */
  actor: string
  ip: string
  action: string
  space_id: string
  node_id: string
  path: string
  details: Record<string, unknown>
  result: 'ok' | 'denied' | 'error'
}

export interface AuditPage {
  items: AuditEvent[]
  /** Pass as `before` to get the next page; null on the last one. */
  next_before: number | null
}

export interface TotpEnrolStart {
  enrol_id: string
  totp_secret: string
  otpauth_uri: string
}

/** Details of an image or video for the lightbox: what the listings leave out (camera, folder, albums). */
export interface MediaDetail extends MediaInfo {
  id: string
  space_id: string
  space_name: string
  name: string
  path: string
  folder_path: string
  size: number
  mtime: string
  camera_make: string | null
  camera_model: string | null
  favorite: boolean
  albums: Array<{ id: string; name: string }>
}

/** A folder that directly contains photos or videos: a folder album. */
export interface FolderAlbum {
  space_id: string
  space_name: string
  /** Path of the folder in its space ("/" for the root). */
  path: string
  name: string
  count: number
  first_at: string
  last_at: string
  cover: PhotoItem
}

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
export interface Album {
  id: string
  name: string
  created_at: string
  updated_at: string
  /** Items stored; those whose file vanished are hidden when the album is opened. */
  count: number
  cover: PhotoItem | null
}

export interface AlbumView {
  album: Album
  items: PhotoItem[]
  skipped_spaces: SkippedSpace[]
  /** Id of the chosen cover; null when the cover is the first item. */
  cover_id: string | null
}

/** A file of a space, as album requests name it. */
export interface NodeRef {
  space_id: string
  id: string
}
/** Destination of "apply as folder": a folder of a space (without leading slash; "" is the root). */
export interface AlbumApplyRequest {
  space_id: string
  path: string
}

export interface AlbumApplyPreview {
  space_id: string
  path: string
  /** False when the folder would be created. */
  dest_exists: boolean
  movable: number
  /** The folders the files leave ("" is the root of the space), the largest first. */
  sources: Array<{ path: string; count: number }>
  already_there: number
  other_space: number
  missing: number
}

export interface AlbumApplyJob {
  id: string
  space_id: string
  path: string
  status: 'running' | 'done'
  total: number
  done: number
  moved: number
  skipped: number
  failed: number
  /** `code` is the API error code of the cause (translated like an API error); `message` is its English text. */
  errors: Array<{ name: string; message: string; code?: string }>
  started_at: string
  finished_at: string | null
}

export interface AlbumApplied {
  id: string
  space_id: string
  folder_id: string
  path: string
  folder_exists: boolean
  applied_at: string
  moved: number
  skipped: number
  failed: number
  undone_at: string | null
  can_undo: boolean
}

export interface AlbumApplyState {
  job: AlbumApplyJob | null
  applied: AlbumApplied | null
}

export interface AlbumApplyUndo {
  restored: number
  conflicts: Array<{ name: string; reason: 'gone' | 'moved' | 'folder_gone' | 'failed' }>
}
