package domain

import (
	"strings"
	"time"
)

// Live Photos: a still (HEIC or JPEG) and a short video (MOV or MP4) that have the same base name in the same
// folder, as the iPhone and several Android cameras write them.
const (
	// LivePhotoWindow is how far apart the capture times of a still and its video may be.
	LivePhotoWindow = 3 * time.Second
	// LivePhotoMaxDuration is the longest video that can be the companion of a still.
	LivePhotoMaxDuration = 10 * time.Second
	// maxZoneOffset bounds the time zone difference tolerated by SameInstant.
	maxZoneOffset = 15 * time.Hour
	zoneStep      = 15 * time.Minute
)

var (
	liveStillExts = map[string]bool{".heic": true, ".heif": true, ".jpg": true, ".jpeg": true}
	liveVideoExts = map[string]bool{".mov": true, ".mp4": true, ".m4v": true}
)

// LiveBase splits a file name into its base (without the last extension) and its lowercase extension.
func LiveBase(name string) (base, ext string) {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 {
		return name, ""
	}
	return name[:i], strings.ToLower(name[i:])
}

// IsLiveStill reports whether a file name can be the still of a Live Photo.
func IsLiveStill(name string) bool { _, e := LiveBase(name); return liveStillExts[e] }

// IsLiveVideo reports whether a file name can be the video of a Live Photo.
func IsLiveVideo(name string) bool { _, e := LiveBase(name); return liveVideoExts[e] }

// SameInstant reports whether two capture times are the same moment to within LivePhotoWindow. The EXIF time of a
// still carries no time zone while the creation time of a QuickTime video is UTC, so a difference of a whole
// number of quarter hours (every time zone offset) is tolerated, up to fifteen hours.
func SameInstant(a, b time.Time) bool {
	d := a.Sub(b)
	if d < 0 {
		d = -d
	}
	if d > maxZoneOffset+LivePhotoWindow {
		return false
	}
	r := d % zoneStep
	return r <= LivePhotoWindow || zoneStep-r <= LivePhotoWindow
}
