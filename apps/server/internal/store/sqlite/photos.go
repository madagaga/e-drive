package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math/bits"
	"path"
	"sort"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// photoHidden lists the folders that keep their content out of the timeline: tombstoned folders and
// hidden ones (name starting with "."), with everything below them. A node below a tombstoned folder
// is not tombstoned itself, hence the recursion. The set is small (folders only) and computed once
// per statement.
//
// TODO: per-space / per-folder exclusions configured by the user (PLAN 8.3) come on top of this.
const photoHidden = `WITH RECURSIVE hidden(id) AS (
	SELECT id FROM nodes WHERE kind = 'folder' AND parent_id IS NOT NULL AND (missing_since IS NOT NULL OR name LIKE '.%')
	UNION
	SELECT n.id FROM nodes n JOIN hidden h ON n.parent_id = h.id WHERE n.kind = 'folder')`

// photoVisible is the part of the WHERE clause that keeps visible files (aliases m and n).
// Masked files (hidden by the user, see FlagStore) are not visible anywhere in e-drive.
const photoVisible = `n.missing_since IS NULL AND n.masked_at IS NULL AND n.name NOT LIKE '.%' AND n.parent_id NOT IN (SELECT id FROM hidden)`

// photoListedAny adds what the timeline leaves out among the visible files: the video of a Live Photo, shown
// through its still. photoListed is what the timeline shows: archived pictures are left out too.
const (
	photoListedAny = photoVisible + ` AND NOT (m.kind = 'video' AND m.live_with IS NOT NULL)`
	photoListed    = photoListedAny + ` AND n.archived_at IS NULL`
	// photoArchived is what the archive view shows.
	photoArchived = photoListedAny + ` AND n.archived_at IS NOT NULL`
)

const (
	qPhotoFolderCond = ` AND n.parent_id = ?`
	qPhotoFolders    = photoHidden + ` SELECT n.parent_id, COUNT(*), MIN(m.taken_at), MAX(m.taken_at)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.taken_at IS NOT NULL AND ` + photoListed + ` GROUP BY n.parent_id ORDER BY MAX(m.taken_at) DESC`
)

func qPhotoSummary(folder bool) string {
	q := photoHidden + ` SELECT CAST(strftime('%Y', m.taken_at / 1000000000, 'unixepoch', ?) AS INTEGER) AS y,
	                  CAST(strftime('%m', m.taken_at / 1000000000, 'unixepoch', ?) AS INTEGER) AS mo, COUNT(*)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.taken_at IS NOT NULL AND ` + photoListed
	if folder {
		q += qPhotoFolderCond
	}
	return q + ` GROUP BY y, mo ORDER BY y DESC, mo DESC`
}

// qPhotoPending counts the media still to be processed: first those whose metadata is not extracted, then those
// that only wait for their thumbnail.
func qPhotoPending(folder bool) string {
	q := photoHidden + ` SELECT COALESCE(SUM(m.meta_done = 0), 0), COALESCE(SUM(m.meta_done <> 0), 0)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.thumb_status = 'pending' AND ` + photoVisible
	if folder {
		q += qPhotoFolderCond
	}
	return q
}

// qPhotoList builds the timeline query for a position mode.
func qPhotoList(tie domain.PhotoTie, withPos, folder, archived bool) string {
	cond := photoListed
	if archived {
		cond = photoArchived
	}
	q := photoHidden + ` SELECT n.id, n.parent_id, n.name, n.size, n.mtime, ` + mediaColumns + `,
	        EXISTS (SELECT 1 FROM favorites f WHERE f.node_uuid = n.uuid)
	      FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	      WHERE m.taken_at IS NOT NULL AND ` + cond
	if folder {
		q += qPhotoFolderCond
	}
	if withPos {
		switch tie {
		case domain.PhotoTieExclude:
			q += ` AND m.taken_at < ?`
		case domain.PhotoTieInclude:
			q += ` AND m.taken_at <= ?`
		case domain.PhotoTieAfterUUID:
			q += ` AND (m.taken_at < ? OR (m.taken_at = ? AND m.node_uuid > ?))`
		}
	}
	return q + ` ORDER BY m.taken_at DESC, m.node_uuid LIMIT ?`
}

// wrapScanner scans extra destinations before and after those of the wrapped scan.
type wrapScanner struct {
	row       scanner
	pre, post []any
}

func (w wrapScanner) Scan(dest ...any) error {
	all := make([]any, 0, len(w.pre)+len(dest)+len(w.post))
	all = append(all, w.pre...)
	all = append(all, dest...)
	return w.row.Scan(append(all, w.post...)...)
}

// folderID resolves the logical path of a visible folder to its node id.
func (d *SpaceDB) folderID(ctx context.Context, p string) (int64, error) {
	n, err := d.Root(ctx)
	if err != nil {
		return 0, err
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" {
			continue
		}
		if n, err = d.GetChild(ctx, n.ID, seg); err != nil {
			return 0, fmt.Errorf("folder %q: %w", p, domain.ErrNotFound)
		}
		if n.MissingSince != nil || n.Kind != domain.KindFolder {
			return 0, fmt.Errorf("folder %q: %w", p, domain.ErrNotFound)
		}
	}
	return n.ID, nil
}

// ListPhotos implements domain.PhotoStore.
func (d *SpaceDB) ListPhotos(ctx context.Context, pos *domain.PhotoPos, limit int, f domain.PhotoFilter) ([]domain.Photo, error) {
	var folder *int64
	if f.Folder != nil {
		id, err := d.folderID(ctx, *f.Folder)
		if err != nil {
			return nil, err
		}
		folder = &id
	}
	return d.listPhotos(ctx, pos, limit, folder, f.Archived)
}

func (d *SpaceDB) listPhotos(ctx context.Context, pos *domain.PhotoPos, limit int, folder *int64, archived bool) ([]domain.Photo, error) {
	if limit <= 0 {
		return nil, nil
	}
	var args []any
	if folder != nil {
		args = append(args, *folder)
	}
	if pos != nil {
		t := pos.TakenAt.UnixNano()
		switch pos.Tie {
		case domain.PhotoTieAfterUUID:
			args = append(args, t, t, pos.UUID)
		default:
			args = append(args, t)
		}
	}
	args = append(args, limit)
	rows, err := d.reader.QueryContext(ctx, qPhotoList(posTie(pos), pos != nil, folder != nil, archived), args...)
	if err != nil {
		return nil, fmt.Errorf("list photos: %w", err)
	}
	return d.collectPhotos(ctx, rows, limit)
}

// collectPhotos reads timeline rows (qPhotoList columns), closes them and fills in the paths.
func (d *SpaceDB) collectPhotos(ctx context.Context, rows *sql.Rows, hint int) ([]domain.Photo, error) {
	var out []domain.Photo
	parents := make([]int64, 0, min(hint, 1024))
	for rows.Next() {
		var (
			id, size, mtime int64
			parent          sql.NullInt64
			name            string
			fav             int
		)
		m, err := scanMedia(wrapScanner{row: rows, pre: []any{&id, &parent, &name, &size, &mtime}, post: []any{&fav}})
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan photo: %w", err)
		}
		n := domain.Node{ID: id, UUID: m.NodeUUID, Kind: domain.KindFile, Name: name, Size: size, Mtime: time.Unix(0, mtime).UTC()}
		if parent.Valid {
			v := parent.Int64
			n.ParentID = &v
		}
		out = append(out, domain.Photo{Node: n, Info: m, Favorite: fav != 0})
		parents = append(parents, parent.Int64)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("list photos: %w", err)
	}
	rows.Close()

	// Paths: one ancestry lookup per distinct folder of the page.
	dirs := map[int64]string{}
	for i := range out {
		dir, ok := dirs[parents[i]]
		if !ok {
			p, _, err := d.pathOf(ctx, parents[i]) // "" for the root of the space
			if err != nil {
				return nil, err
			}
			dir = p
			dirs[parents[i]] = dir
		}
		out[i].Path = path.Join(dir, out[i].Node.Name)
	}
	return out, nil
}

func posTie(p *domain.PhotoPos) domain.PhotoTie {
	if p == nil {
		return domain.PhotoTieExclude
	}
	return p.Tie
}

// PhotoSummary implements domain.PhotoStore.
func (d *SpaceDB) PhotoSummary(ctx context.Context, tzOffsetMinutes int, f domain.PhotoFilter) (domain.PhotoSummary, error) {
	var s domain.PhotoSummary
	var folderArgs []any
	if f.Folder != nil {
		id, err := d.folderID(ctx, *f.Folder)
		if err != nil {
			return s, err
		}
		folderArgs = []any{id}
	}
	mod := fmt.Sprintf("%+d minutes", tzOffsetMinutes)
	rows, err := d.reader.QueryContext(ctx, qPhotoSummary(f.Folder != nil), append([]any{mod, mod}, folderArgs...)...)
	if err != nil {
		return s, fmt.Errorf("photo summary: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m domain.PhotoMonth
		if err := rows.Scan(&m.Year, &m.Month, &m.Count); err != nil {
			return s, fmt.Errorf("scan photo summary: %w", err)
		}
		s.Months = append(s.Months, m)
	}
	if err := rows.Err(); err != nil {
		return s, fmt.Errorf("photo summary: %w", err)
	}
	if err := d.reader.QueryRowContext(ctx, qPhotoPending(f.Folder != nil), folderArgs...).Scan(&s.Indexing, &s.ThumbPending); err != nil {
		return s, fmt.Errorf("count pending media: %w", err)
	}
	return s, nil
}

// MediaFolders implements domain.PhotoStore.
func (d *SpaceDB) MediaFolders(ctx context.Context) ([]domain.MediaFolder, error) {
	rows, err := d.reader.QueryContext(ctx, qPhotoFolders)
	if err != nil {
		return nil, fmt.Errorf("list media folders: %w", err)
	}
	type agg struct {
		parent      int64
		count       int
		first, last int64
	}
	var aggs []agg
	for rows.Next() {
		var a agg
		if err := rows.Scan(&a.parent, &a.count, &a.first, &a.last); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan media folder: %w", err)
		}
		aggs = append(aggs, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("list media folders: %w", err)
	}
	rows.Close()
	root, err := d.Root(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.MediaFolder
	for _, a := range aggs {
		p := ""
		if a.parent != root.ID {
			var hidden bool
			if p, hidden, err = d.pathOf(ctx, a.parent); err != nil {
				return nil, err
			} else if hidden {
				continue
			}
		}
		cover, err := d.listPhotos(ctx, nil, 1, &a.parent, false)
		if err != nil {
			return nil, err
		}
		if len(cover) == 0 {
			continue
		}
		out = append(out, domain.MediaFolder{
			Path: p, Count: a.count, Cover: cover[0],
			First: time.Unix(0, a.first).UTC(), Last: time.Unix(0, a.last).UTC(),
		})
	}
	return out, nil
}

// bandProbes lists the 16-bit values within r bit flips of v.
func bandProbes(v uint16, r int) []int64 {
	out := []int64{int64(v)}
	if r >= 1 {
		for i := 0; i < 16; i++ {
			out = append(out, int64(v^(1<<i)))
		}
	}
	if r >= 2 {
		for i := 0; i < 16; i++ {
			for j := i + 1; j < 16; j++ {
				out = append(out, int64(v^(1<<i)^(1<<j)))
			}
		}
	}
	return out
}

// SimilarPhotos implements domain.PhotoStore. The hash is cut into four 16-bit bands; two hashes within
// maxDistance bits differ by at most maxDistance/4 bits in at least one band (pigeonhole), so the candidates are
// the rows that have, in some band, a value within that many flips of the query's: four index lookups with a few
// dozen values each. The exact distance is then computed in Go.
func (d *SpaceDB) SimilarPhotos(ctx context.Context, hash uint64, maxDistance int, exclude string, limit int) ([]domain.SimilarPhoto, error) {
	if limit <= 0 {
		return nil, nil
	}
	if maxDistance < 0 || maxDistance > domain.MaxSimilarDistance {
		return nil, fmt.Errorf("max distance must be between 0 and %d: %w", domain.MaxSimilarDistance, domain.ErrInvalid)
	}
	r := maxDistance / 4
	var cond []string
	var args []any
	for band := 0; band < 4; band++ {
		probes := bandProbes(uint16(hash>>(16*band)), r)
		ph := strings.TrimSuffix(strings.Repeat("?,", len(probes)), ",")
		cond = append(cond, fmt.Sprintf("((m.phash >> %d) & 65535) IN (%s)", 16*band, ph))
		for _, p := range probes {
			args = append(args, p)
		}
	}
	args = append(args, exclude, 5000)
	q := photoHidden + ` SELECT n.id, n.parent_id, n.name, n.size, n.mtime, ` + mediaColumns + `,
	        EXISTS (SELECT 1 FROM favorites f WHERE f.node_uuid = n.uuid)
	      FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	      WHERE m.phash IS NOT NULL AND m.taken_at IS NOT NULL AND (` + strings.Join(cond, " OR ") + `) AND ` + photoListed + `
	        AND m.node_uuid <> ? LIMIT ?`
	rows, err := d.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("similar photos: %w", err)
	}
	ps, err := d.collectPhotos(ctx, rows, 64)
	if err != nil {
		return nil, err
	}
	var out []domain.SimilarPhoto
	for _, p := range ps {
		if p.Info.PHash == nil {
			continue
		}
		if dist := bits.OnesCount64(*p.Info.PHash ^ hash); dist <= maxDistance {
			out = append(out, domain.SimilarPhoto{Photo: p, Distance: dist})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Distance != out[j].Distance {
			return out[i].Distance < out[j].Distance
		}
		return out[i].Info.TakenAt.After(*out[j].Info.TakenAt)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
