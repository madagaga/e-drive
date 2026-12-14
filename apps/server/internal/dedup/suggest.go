package dedup

import "time"

// Signals are what the choice of the suggested original looks at for one member.
type Signals struct {
	Path      string
	Width     int
	Height    int
	ExifScore int // number of metadata fields that are present (capture time from EXIF, camera, GPS, orientation)
	// Time is when the picture was taken (EXIF) or the modification time of the file; zero when unknown.
	Time     time.Time
	Favorite bool
	Albums   int
}

// Reasons of the suggestion, in the order of the criteria.
const (
	ReasonAlbum      = "In an album"
	ReasonFavorite   = "Favourite"
	ReasonResolution = "Highest resolution"
	ReasonMetadata   = "Most complete metadata"
	ReasonOldest     = "Oldest"
	ReasonShortPath  = "Shortest path"
	ReasonFirst      = "First by path"
)

// ReasonCode is the stable code of a reason (clients translate it), "" for an unknown text.
func ReasonCode(reason string) string {
	switch reason {
	case ReasonAlbum:
		return "album"
	case ReasonFavorite:
		return "favorite"
	case ReasonResolution:
		return "resolution"
	case ReasonMetadata:
		return "metadata"
	case ReasonOldest:
		return "oldest"
	case ReasonShortPath:
		return "shortPath"
	case ReasonFirst:
		return "first"
	}
	return ""
}

// The criteria, in order: a copy that is in an album or a favourite (trashing it would drop that link, so it is
// protected first); the highest resolution; the most complete EXIF; the oldest; the shortest path; the path in
// alphabetical order, which makes the choice deterministic.
const numCriteria = 6

// compare returns whether a is better than b and the criterion that decided (numCriteria when they are identical).
func compare(a, b Signals) (better bool, criterion int) {
	switch {
	case (a.Albums > 0) != (b.Albums > 0):
		return a.Albums > 0, 0
	case a.Favorite != b.Favorite:
		return a.Favorite, 0
	}
	if pa, pb := a.Width*a.Height, b.Width*b.Height; pa != pb {
		return pa > pb, 1
	}
	if a.ExifScore != b.ExifScore {
		return a.ExifScore > b.ExifScore, 2
	}
	if !a.Time.IsZero() && !b.Time.IsZero() && !a.Time.Equal(b.Time) {
		return a.Time.Before(b.Time), 3
	}
	if len(a.Path) != len(b.Path) {
		return len(a.Path) < len(b.Path), 4
	}
	if a.Path != b.Path {
		return a.Path < b.Path, 5
	}
	return false, numCriteria
}

// Suggest returns the index of the member to keep and why: the first criterion (in priority order) that sets the
// winner apart from at least one other member.
func Suggest(sigs []Signals) (idx int, reason string) {
	if len(sigs) == 0 {
		return -1, ""
	}
	for i := 1; i < len(sigs); i++ {
		if better, _ := compare(sigs[i], sigs[idx]); better {
			idx = i
		}
	}
	best := numCriteria
	for i := range sigs {
		if i == idx {
			continue
		}
		if _, c := compare(sigs[idx], sigs[i]); c < best {
			best = c
		}
	}
	switch best {
	case 0:
		if sigs[idx].Albums > 0 {
			return idx, ReasonAlbum
		}
		return idx, ReasonFavorite
	case 1:
		return idx, ReasonResolution
	case 2:
		return idx, ReasonMetadata
	case 3:
		return idx, ReasonOldest
	case 4:
		return idx, ReasonShortPath
	}
	return idx, ReasonFirst
}
