package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/bits"
	"path"
	"sort"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// photoHidden lists the folders that keep their content out of the timeline: tombstoned folders and
// hidden ones (name starting with "." or flagged by the user, see FlagStore), with everything below them. A node below a tombstoned folder
// is not tombstoned itself, hence the recursion. The set is small (folders only) and computed once
// per statement.
const photoHidden = `WITH RECURSIVE hidden(id) AS (
	SELECT id FROM nodes WHERE kind = 'folder' AND parent_id IS NOT NULL AND (missing_since IS NOT NULL OR masked_at IS NOT NULL OR name LIKE '.%')
	UNION
	SELECT n.id FROM nodes n JOIN hidden h ON n.parent_id = h.id WHERE n.kind = 'folder')`

// photoTimelineHidden is photoHidden plus two more kinds of folder, for the queries of Photos only (Drive and
// the duplicates keep seeing them): those named like the cache of an application or of the system
// (domain.DefaultPhotoExcludedFolders), anywhere, and those the owner excluded (table photo_exclusions; the
// root of the space is one of them when the whole space is excluded).
var photoTimelineHidden = `WITH RECURSIVE hidden(id) AS (
	SELECT id FROM nodes WHERE kind = 'folder' AND (
	  (parent_id IS NOT NULL AND (missing_since IS NOT NULL OR masked_at IS NOT NULL OR name LIKE '.%' OR name COLLATE NOCASE IN (` + quotedNames(domain.DefaultPhotoExcludedFolders) + `)))
	  OR uuid IN (SELECT node_uuid FROM photo_exclusions))
	UNION
	SELECT n.id FROM nodes n JOIN hidden h ON n.parent_id = h.id WHERE n.kind = 'folder')`

// quotedNames renders constant names as SQL string literals.
func quotedNames(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = "'" + strings.ReplaceAll(n, "'", "''") + "'"
	}
	return strings.Join(q, ", ")
}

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

var qPhotoFolders = photoTimelineHidden + ` SELECT n.parent_id, COUNT(*), MIN(m.taken_at), MAX(m.taken_at)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.taken_at IS NOT NULL AND ` + photoListed + ` GROUP BY n.parent_id ORDER BY MAX(m.taken_at) DESC`

// photoClause is the part of a timeline query that a PhotoFilter adds to the WHERE clause (aliases m and n),
// with its arguments, in order.
type photoClause struct {
	sql  string
	args []any
}

func (c *photoClause) add(cond string, args ...any) {
	c.sql += " AND " + cond
	c.args = append(c.args, args...)
}

// photoClauseFor resolves a filter (a folder path becomes a node id) into a photoClause. withFilters false keeps
// only the folder and the member list, which is what counting the media still to be processed needs.
func (d *SpaceDB) photoClauseFor(ctx context.Context, f domain.PhotoFilter, withFilters bool) (photoClause, error) {
	var c photoClause
	if f.Folder != nil {
		id, err := d.folderID(ctx, *f.Folder)
		if err != nil {
			return c, err
		}
		c.add("n.parent_id = ?", id)
	}
	if f.OnlyUUIDs != nil {
		b, _ := json.Marshal(f.OnlyUUIDs)
		c.add("n.uuid IN (SELECT value FROM json_each(?))", string(b))
	}
	if !withFilters {
		return c, nil
	}
	if f.Favorite {
		c.add("EXISTS (SELECT 1 FROM favorites fv WHERE fv.node_uuid = n.uuid)")
	}
	if f.Kind != "" {
		c.add("m.kind = ?", f.Kind)
	}
	if f.Camera != "" {
		c.add("TRIM(COALESCE(m.camera_make, '') || ' ' || COALESCE(m.camera_model, '')) = ?", f.Camera)
	}
	// A free-text search: every word is a part of the name or of the camera. A word of one or two characters is only
	// found at the beginning of a word of the name.
	for _, w := range searchWords(f.Text) {
		if longEnough(w) {
			c.add("(n.id IN (SELECT rowid FROM nodes_tri WHERE nodes_tri MATCH ?) OR (COALESCE(m.camera_make, '') || ' ' || COALESCE(m.camera_model, '')) LIKE ?)", `"`+w+`"`, "%"+w+"%")
			continue
		}
		c.add("(n.id IN (SELECT rowid FROM nodes_fts WHERE nodes_fts MATCH ?) OR (COALESCE(m.camera_make, '') || ' ' || COALESCE(m.camera_model, '')) LIKE ?)", `"`+w+`"*`, "%"+w+"%")
	}
	if f.From != nil {
		c.add("m.taken_at >= ?", f.From.UnixNano())
	}
	if f.To != nil {
		c.add("m.taken_at < ?", f.To.UnixNano())
	}
	return c, nil
}

func qPhotoSummary(c photoClause) string {
	return photoTimelineHidden + ` SELECT CAST(strftime('%Y', m.taken_at / 1000000000, 'unixepoch', ?) AS INTEGER) AS y,
	                  CAST(strftime('%m', m.taken_at / 1000000000, 'unixepoch', ?) AS INTEGER) AS mo, COUNT(*)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.taken_at IS NOT NULL AND ` + photoListed + c.sql + ` GROUP BY y, mo ORDER BY y DESC, mo DESC`
}

// qPhotoPending counts the media still to be processed: first those whose metadata is not extracted, then those
// that only wait for their thumbnail.
func qPhotoPending(c photoClause) string {
	return photoTimelineHidden + ` SELECT COALESCE(SUM(m.meta_done = 0), 0), COALESCE(SUM(m.meta_done <> 0), 0)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.thumb_status = 'pending' AND ` + photoVisible + c.sql
}

// qPhotoList builds the timeline query for a position mode.
func qPhotoList(tie domain.PhotoTie, withPos bool, c photoClause, archived bool) string {
	cond := photoListed
	if archived {
		cond = photoArchived
	}
	q := photoTimelineHidden + ` SELECT n.id, n.parent_id, n.name, n.size, n.mtime, ` + mediaColumns + `,
	        EXISTS (SELECT 1 FROM favorites f WHERE f.node_uuid = n.uuid)
	      FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	      WHERE m.taken_at IS NOT NULL AND ` + cond + c.sql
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
	c, err := d.photoClauseFor(ctx, f, true)
	if err != nil {
		return nil, err
	}
	return d.listPhotos(ctx, pos, limit, c, f.Archived)
}

func (d *SpaceDB) listPhotos(ctx context.Context, pos *domain.PhotoPos, limit int, c photoClause, archived bool) ([]domain.Photo, error) {
	if limit <= 0 {
		return nil, nil
	}
	args := append([]any(nil), c.args...)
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
	rows, err := d.reader.QueryContext(ctx, qPhotoList(posTie(pos), pos != nil, c, archived), args...)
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
	c, err := d.photoClauseFor(ctx, f, true)
	if err != nil {
		return s, err
	}
	pending, err := d.photoClauseFor(ctx, f, false)
	if err != nil {
		return s, err
	}
	mod := fmt.Sprintf("%+d minutes", tzOffsetMinutes)
	rows, err := d.reader.QueryContext(ctx, qPhotoSummary(c), append([]any{mod, mod}, c.args...)...)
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
	if err := d.reader.QueryRowContext(ctx, qPhotoPending(pending), pending.args...).Scan(&s.Indexing, &s.ThumbPending); err != nil {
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
		cover, err := d.listPhotos(ctx, nil, 1, photoClause{sql: " AND n.parent_id = ?", args: []any{a.parent}}, false)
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
	q := photoTimelineHidden + ` SELECT n.id, n.parent_id, n.name, n.size, n.mtime, ` + mediaColumns + `,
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

// PhotoCameras implements domain.PhotoStore.
func (d *SpaceDB) PhotoCameras(ctx context.Context) ([]domain.CameraCount, error) {
	rows, err := d.reader.QueryContext(ctx, photoTimelineHidden+` SELECT TRIM(COALESCE(m.camera_make, '') || ' ' || COALESCE(m.camera_model, '')) AS cam, COUNT(*)
	                FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                WHERE m.taken_at IS NOT NULL AND `+photoListed+` GROUP BY cam HAVING cam <> '' ORDER BY COUNT(*) DESC, cam`)
	if err != nil {
		return nil, fmt.Errorf("list cameras: %w", err)
	}
	defer rows.Close()
	var out []domain.CameraCount
	for rows.Next() {
		var c domain.CameraCount
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			return nil, fmt.Errorf("scan camera: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetPhotoExcluded implements domain.PhotoStore.
func (d *SpaceDB) SetPhotoExcluded(ctx context.Context, folder string, excluded bool) error {
	id, err := d.folderID(ctx, folder)
	if err != nil {
		return err
	}
	return d.inTx(ctx, func(tx *sql.Tx) error {
		var uuid string
		if err := tx.QueryRowContext(ctx, `SELECT uuid FROM nodes WHERE id = ?`, id).Scan(&uuid); err != nil {
			return fmt.Errorf("query folder: %w", err)
		}
		if excluded {
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO photo_exclusions (node_uuid, created_at) VALUES (?, ?)`, uuid, time.Now().UnixNano())
		} else {
			_, err = tx.ExecContext(ctx, `DELETE FROM photo_exclusions WHERE node_uuid = ?`, uuid)
		}
		if err != nil {
			return fmt.Errorf("update photo exclusions: %w", err)
		}
		return nil
	})
}

// PhotoExclusions implements domain.PhotoStore.
func (d *SpaceDB) PhotoExclusions(ctx context.Context) ([]domain.PhotoExclusion, error) {
	rows, err := d.reader.QueryContext(ctx, `SELECT n.id, n.parent_id IS NULL FROM photo_exclusions e JOIN nodes n ON n.uuid = e.node_uuid
	                WHERE n.missing_since IS NULL ORDER BY e.created_at, n.id`)
	if err != nil {
		return nil, fmt.Errorf("list photo exclusions: %w", err)
	}
	type ent struct {
		id   int64
		root bool
	}
	var ents []ent
	for rows.Next() {
		var e ent
		if err := rows.Scan(&e.id, &e.root); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan photo exclusion: %w", err)
		}
		ents = append(ents, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	var out []domain.PhotoExclusion
	for _, e := range ents {
		if e.root {
			out = append(out, domain.PhotoExclusion{Path: ""})
			continue
		}
		p, gone, err := d.pathOf(ctx, e.id)
		if err != nil {
			return nil, err
		}
		if gone {
			continue
		}
		out = append(out, domain.PhotoExclusion{Path: p})
	}
	return out, nil
}
