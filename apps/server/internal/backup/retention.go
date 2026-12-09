package backup

import (
	"fmt"
	"sort"
	"time"
)

// Policy is the grandfather-father-son retention: the newest snapshot of each of the last Daily days, Weekly
// ISO weeks and Monthly months that have one. The newest snapshot is always kept.
type Policy struct{ Daily, Weekly, Monthly int }

// Select splits the complete snapshots into the ones to keep and the ones to delete. Names that are not snapshot
// names are in neither list. It is a pure function of the names.
func (p Policy) Select(names []string) (keep, drop []string) {
	type snap struct {
		name string
		at   time.Time
	}
	var snaps []snap
	for _, n := range names {
		if t, ok := ParseSnapshotName(n); ok {
			snaps = append(snaps, snap{n, t})
		}
	}
	sort.Slice(snaps, func(i, j int) bool {
		if !snaps[i].at.Equal(snaps[j].at) {
			return snaps[i].at.After(snaps[j].at)
		}
		return snaps[i].name > snaps[j].name
	})
	kept := map[string]bool{}
	bucket := func(limit int, key func(time.Time) string) {
		seen := map[string]bool{}
		for _, s := range snaps {
			k := key(s.at)
			if seen[k] {
				continue
			}
			if len(seen) >= limit {
				return
			}
			seen[k] = true
			kept[s.name] = true
		}
	}
	if len(snaps) > 0 {
		kept[snaps[0].name] = true
	}
	bucket(p.Daily, func(t time.Time) string { return t.Format("2006-01-02") })
	bucket(p.Weekly, func(t time.Time) string {
		y, w := t.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	})
	bucket(p.Monthly, func(t time.Time) string { return t.Format("2006-01") })
	for _, s := range snaps { // newest first
		if kept[s.name] {
			keep = append(keep, s.name)
		} else {
			drop = append(drop, s.name)
		}
	}
	return keep, drop
}
