package domain

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Media kinds.
const (
	MediaImage = "image"
	MediaVideo = "video"
)

// Thumbnail statuses of a media row.
const (
	ThumbPending     = "pending"
	ThumbDone        = "done"
	ThumbFailed      = "failed"
	ThumbUnsupported = "unsupported" // no tool or format that can produce one (may be retried when a tool appears)
)

// Where the capture time of a media row comes from.
const (
	TakenExif    = "exif"    // EXIF / QuickTime metadata
	TakenSidecar = "sidecar" // sidecar metadata delivered next to the file (Google Takeout JSON); below EXIF, above the file time
	TakenFile    = "file"    // modification time of the file
	TakenUpload  = "upload"  // time the file entered the index (no usable file time)
)

// Origins of a media row, which decide the priority of its processing.
const (
	MediaOriginUpload   = "upload"   // ingested through an upload
	MediaOriginScan     = "scan"     // found by a scan of a space that was already indexed
	MediaOriginBackfill = "backfill" // found by the first scan of a space, or by the start-up catch-up
)

type mediaType struct{ kind, mime string }

// mediaTypes maps a lowercase file extension (with the dot) to its media kind and
// MIME type. Raw formats are listed only when their metadata can be read.
var mediaTypes = map[string]mediaType{
	".jpg": {MediaImage, "image/jpeg"}, ".jpeg": {MediaImage, "image/jpeg"}, ".png": {MediaImage, "image/png"},
	".gif": {MediaImage, "image/gif"}, ".webp": {MediaImage, "image/webp"}, ".avif": {MediaImage, "image/avif"},
	".heic": {MediaImage, "image/heic"}, ".heif": {MediaImage, "image/heif"},
	".tif": {MediaImage, "image/tiff"}, ".tiff": {MediaImage, "image/tiff"}, ".bmp": {MediaImage, "image/bmp"},
	".cr2": {MediaImage, "image/x-canon-cr2"}, ".cr3": {MediaImage, "image/x-canon-cr3"},
	".dng": {MediaImage, "image/x-adobe-dng"}, ".nef": {MediaImage, "image/x-nikon-nef"},
	".arw": {MediaImage, "image/x-sony-arw"}, ".rw2": {MediaImage, "image/x-panasonic-rw2"},
	".orf": {MediaImage, "image/x-olympus-orf"}, ".pef": {MediaImage, "image/x-pentax-pef"},
	".mp4": {MediaVideo, "video/mp4"}, ".m4v": {MediaVideo, "video/mp4"}, ".mov": {MediaVideo, "video/quicktime"},
	".webm": {MediaVideo, "video/webm"}, ".mkv": {MediaVideo, "video/x-matroska"}, ".avi": {MediaVideo, "video/x-msvideo"},
	".3gp": {MediaVideo, "video/3gpp"}, ".mts": {MediaVideo, "video/mp2t"}, ".m2ts": {MediaVideo, "video/mp2t"},
}

// MediaTypeOf returns the media kind and MIME type of a file name, judged by its
// extension (case-insensitive); ok is false for anything that is not an image or a video.
func MediaTypeOf(name string) (kind, mime string, ok bool) {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return "", "", false
	}
	t, ok := mediaTypes[strings.ToLower(name[i:])]
	return t.kind, t.mime, ok
}

// MediaExtensions returns the extensions (with the dot, lowercase, sorted) known by MediaTypeOf.
func MediaExtensions() []string {
	out := make([]string, 0, len(mediaTypes))
	for e := range mediaTypes {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// MediaInfo is the media metadata and thumbnail state of one file of a space.
// Rows are keyed by the node uuid, so they follow the file through renames and moves.
type MediaInfo struct {
	NodeUUID string
	Kind     string // MediaImage or MediaVideo, from the file extension
	Mime     string
	// FileSize and FileMtime are those of the file when the row was last refreshed:
	// a different size or mtime in the index makes the row stale (see SyncMedia).
	FileSize  int64
	FileMtime time.Time
	// MetaDone is true once the metadata below has been extracted.
	MetaDone    bool
	TakenAt     *time.Time
	TakenSource string
	// Width and Height are the displayed dimensions (orientation applied), 0 when unknown.
	Width, Height int
	// Orientation is the EXIF orientation (1-8), 0 when unknown.
	Orientation int
	// Rotation is the user's rotation in degrees clockwise (0, 90, 180 or 270), applied on top of the
	// orientation to the derivatives and to the reported size. The original file is never written.
	Rotation    int
	CameraMake  string
	CameraModel string
	GPSLat      *float64
	GPSLon      *float64
	DurationMs  int64 // videos, 0 when unknown
	// Codec is the video codec as a four-character code (avc1, hvc1, av01...), "" when unknown or not a video.
	Codec string
	// ThumbPreview is true when the thumbnail was made from a preview embedded in the file (raw, HEIC) instead of
	// from a full decode: a candidate for "regenerate in full quality".
	ThumbPreview bool
	// PHash is the 64-bit perceptual hash of the picture (see media.PHash), nil until computed or when it could not be.
	PHash *uint64
	// LiveWith pairs a Live Photo: on the still it is the node uuid of its video, on the video the uuid of its
	// still. "" when not paired.
	LiveWith string

	ThumbStatus string
	ThumbError  string
	// ContentKey names the cached derivatives of the file content (see media.Key).
	ContentKey string

	Origin    string
	AddedAt   time.Time
	UpdatedAt time.Time
}

// HasThumb reports whether a grid thumbnail is available.
func (m MediaInfo) HasThumb() bool { return m.ThumbStatus == ThumbDone && m.ContentKey != "" }

// ValidRotation reports whether d is a rotation the API accepts.
func ValidRotation(d int) bool { return d == 0 || d == 90 || d == 180 || d == 270 }

// DisplaySize returns the width and height as displayed: orientation (already in Width and Height)
// and the user's rotation applied. 0, 0 when unknown.
func (m MediaInfo) DisplaySize() (w, h int) {
	if m.Rotation == 90 || m.Rotation == 270 {
		return m.Height, m.Width
	}
	return m.Width, m.Height
}

// ThumbKey names the content of the derivatives as displayed: the content key, plus the rotation when
// there is one, so that a rotated picture gets a new URL and a new cache entry. "" while there is no thumbnail.
func (m MediaInfo) ThumbKey() string {
	if !m.HasThumb() || m.Rotation == 0 {
		return m.ContentKey
	}
	return m.ContentKey + "-r" + strconv.Itoa(m.Rotation)
}

// ThumbState says whether a thumbnail can be served.
type ThumbState int

// Thumbnail states returned by the media service.
const (
	ThumbReady       ThumbState = iota // Path is the cached file
	ThumbQueued                        // being generated: ask again shortly
	ThumbNone                          // none will be produced (unsupported format, tool missing)
	ThumbFailedState                   // generation failed
	ThumbOriginal                      // the original file is the derivative (a browser-native format that is small enough): serve it inline
)

// Thumb is the answer to a thumbnail request.
type Thumb struct {
	State ThumbState
	Key   string // content key, the basis of the ETag
	Path  string // OS path of the cached WebP file, when State is ThumbReady
	Error string // reason, when State is ThumbNone or ThumbFailedState
	// FilePath is the logical path of the file, when State is ThumbOriginal.
	FilePath string
}

// MediaStore persists the media rows of one space (per-space database).
type MediaStore interface {
	// SyncMedia makes the media table follow the index: it adds a pending row for
	// every visible image or video file that has none, resets the row of a file
	// whose size or mtime changed (back to pending, metadata to be re-extracted),
	// and drops the rows whose node is gone. It returns the number of rows
	// added or reset. origin is recorded on the added rows.
	SyncMedia(ctx context.Context, origin string, now time.Time) (int, error)
	GetMedia(ctx context.Context, nodeUUID string) (MediaInfo, error) // ErrNotFound
	// MediaIn returns the media rows of the visible children of a folder, by node uuid.
	MediaIn(ctx context.Context, parentID int64) (map[string]MediaInfo, error)
	// ListPendingMedia returns up to limit rows waiting for processing, newest first.
	ListPendingMedia(ctx context.Context, limit int) ([]MediaInfo, error)
	// UpdateMedia stores the extracted metadata and the thumbnail outcome of m,
	// but only when the row still has the FileSize and FileMtime of m (the row
	// is untouched, and false returned, when the file changed meanwhile).
	UpdateMedia(ctx context.Context, m MediaInfo) (bool, error)
	// RequeueMedia puts a row back to pending (a cached thumbnail went missing).
	RequeueMedia(ctx context.Context, nodeUUID string) error
	// RetryUnsupportedMedia puts back to pending the rows of that kind that were
	// marked unsupported because a tool was missing. It returns their number.
	RetryUnsupportedMedia(ctx context.Context, kind string) (int, error)
	// SetMediaRotation stores the user's rotation (0, 90, 180 or 270) of a media row. ErrNotFound without a row.
	SetMediaRotation(ctx context.Context, nodeUUID string, degrees int) error
	// PairLive (re)evaluates the Live Photo pairing of a processed row: a still and a short video of the same base
	// name in the same folder (captured at the same instant when both times come from the metadata) are paired,
	// unless the name is ambiguous. A row that no longer qualifies is unpaired.
	PairLive(ctx context.Context, nodeUUID string) error
	// UsedContentKeys returns those of the given content keys that some media row still refers to (the garbage
	// collector of the thumbnail cache deletes the derivatives of the others).
	UsedContentKeys(ctx context.Context, keys []string) ([]string, error)
	PhotoStore
}

// PhotoTie says what a PhotoPos does with the rows captured at exactly its instant.
type PhotoTie int

// Tie modes of a PhotoPos.
const (
	PhotoTieExclude   PhotoTie = iota // skip them
	PhotoTieInclude                   // keep them all
	PhotoTieAfterUUID                 // keep those whose node uuid sorts after UUID
)

// PhotoPos is a position in the timeline order (capture time descending, then node uuid ascending):
// the rows that come after it are wanted.
type PhotoPos struct {
	TakenAt time.Time
	UUID    string // used with PhotoTieAfterUUID
	Tie     PhotoTie
}

// Photo is one timeline entry: a media row with its node.
type Photo struct {
	Node     Node
	Path     string // logical path of the file, without leading slash
	Info     MediaInfo
	Favorite bool
}

// PhotoMonth counts the timeline entries of one calendar month (UTC).
type PhotoMonth struct {
	Year, Month int
	Count       int
}

// PhotoSummary is the shape of the timeline of one space.
type PhotoSummary struct {
	Months []PhotoMonth // newest first
	// Indexing counts the visible media whose metadata is not extracted yet (they are not in the timeline).
	Indexing int
	// ThumbPending counts the visible media that are in the timeline but whose thumbnail is still to be generated.
	ThumbPending int
}

// PhotoFilter narrows the timeline of a space.
type PhotoFilter struct {
	// Folder, when not nil, keeps only the media directly in that folder (logical path, "" or "/" for the root).
	Folder *string
	// Archived lists the archived pictures instead of the timeline (ListPhotos only).
	Archived bool
	// Favorite keeps only the favourites.
	Favorite bool
	// Kind keeps only the pictures (MediaImage) or only the videos (MediaVideo); "" keeps both.
	Kind string
	// Camera keeps only the media of that camera, as CameraName builds it ("Make Model").
	Camera string
	// Text keeps only the media whose name (every word a prefix) or camera matches every word of this free text.
	Text string
	// From and To bound the capture time: From <= taken_at < To. Either may be nil.
	From, To *time.Time
	// OnlyUUIDs, when not nil, keeps only the nodes with these uuids (the members of an album); an empty
	// non-nil slice keeps nothing.
	OnlyUUIDs []string
}

// CameraName is how a camera is shown and filtered on: the make and the model, trimmed and joined.
func CameraName(maker, model string) string {
	return strings.TrimSpace(strings.TrimSpace(maker) + " " + strings.TrimSpace(model))
}

// CameraCount is a camera with the number of listed media it took.
type CameraCount struct {
	Name  string
	Count int
}

// DefaultPhotoExcludedFolders are the names (compared without regard to case) of folders that applications
// and operating systems fill with their own caches and trash: they never feed Photos, wherever they are.
// Folders whose name starts with "." are left out too.
var DefaultPhotoExcludedFolders = []string{
	"@eaDir", "#recycle", "$RECYCLE.BIN", "System Volume Information", "__MACOSX", "Thumbs", "Thumbnails", "lost+found",
}

// PhotoExclusion is a folder the owner left out of Photos. Path is "" for the root of the space, which
// excludes the whole space.
type PhotoExclusion struct {
	Path string
}

// MediaFolder is a folder that directly contains media: a folder album.
type MediaFolder struct {
	Path  string // logical path without leading slash, "" for the root of the space
	Count int
	// Cover is the most recent media of the folder.
	Cover Photo
	// First and Last bound the capture times of the media of the folder.
	First, Last time.Time
}

// PhotoStore lists the media of one space in timeline order.
type PhotoStore interface {
	// ListPhotos returns up to limit entries after pos (the first ones when pos is nil), ordered by
	// capture time descending then node uuid ascending. Only processed rows (known capture time) of
	// visible files are listed: files that are tombstoned or below a tombstoned folder, hidden
	// files and files below a hidden folder (any path segment starting with ".") are left out.
	// ErrNotFound when the filter names a folder that does not exist.
	ListPhotos(ctx context.Context, pos *PhotoPos, limit int, f PhotoFilter) ([]Photo, error)
	// PhotoSummary counts the entries ListPhotos would return, per calendar month of the time zone that is
	// tzOffsetMinutes east of UTC (a fixed offset), and the media still being processed.
	PhotoSummary(ctx context.Context, tzOffsetMinutes int, f PhotoFilter) (PhotoSummary, error)
	// MediaFolders lists the folders that directly contain visible, processed media.
	MediaFolders(ctx context.Context) ([]MediaFolder, error)
	// SimilarPhotos returns the visible, listed pictures (not the video of a Live Photo) other than exclude whose
	// perceptual hash is within maxDistance (at most MaxSimilarDistance) bits of hash, nearest first (then
	// newest), at most limit of them.
	SimilarPhotos(ctx context.Context, hash uint64, maxDistance int, exclude string, limit int) ([]SimilarPhoto, error)
	// PhotoCameras lists the cameras of the listed media with their counts, most used first.
	PhotoCameras(ctx context.Context) ([]CameraCount, error)
	// SetPhotoExcluded leaves the folder (logical path, "" or "/" for the whole space) out of Photos, or puts it
	// back. The folders that are hidden or named like a cache (DefaultPhotoExcludedFolders) are always left out.
	// ErrNotFound when the folder does not exist.
	SetPhotoExcluded(ctx context.Context, folder string, excluded bool) error
	// PhotoExclusions lists the folders left out by the owner.
	PhotoExclusions(ctx context.Context) ([]PhotoExclusion, error)
}

// Bounds of the similar-photos search.
const (
	DefaultSimilarDistance = 6
	// MaxSimilarDistance is the largest Hamming distance the banded index answers exactly.
	MaxSimilarDistance = 11
)

// SimilarityPercent is the similarity, in percent, that a Hamming distance between two 64-bit perceptual hashes
// stands for (the figure the duplicate groups show).
func SimilarityPercent(distance int) int { return 100 - distance*100/64 }

// MinSimilarPercent is the lowest similarity threshold that can be asked for: the one of MaxSimilarDistance.
var MinSimilarPercent = SimilarityPercent(MaxSimilarDistance)

// SimilarDistanceForPercent is the largest Hamming distance that a similarity threshold, in percent, allows,
// rounded to the nearest bit and clamped to 0..MaxSimilarDistance.
func SimilarDistanceForPercent(percent int) int {
	d := ((100-percent)*64 + 50) / 100
	return min(max(d, 0), MaxSimilarDistance)
}

// SimilarPhoto is a picture close to another one.
type SimilarPhoto struct {
	Photo
	Distance int // Hamming distance of the perceptual hashes
}

// MediaDetail is everything the lightbox shows about a media file.
type MediaDetail struct {
	SpaceID   string
	SpaceName string
	Node      Node
	Path      string // logical path of the file, without leading slash
	Info      MediaInfo
	Favorite  bool
}
