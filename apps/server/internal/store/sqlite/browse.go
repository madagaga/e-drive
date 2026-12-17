package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"path"

	"e-drive/internal/domain"
)

var _ domain.BrowseStore = (*SpaceDB)(nil)

// extExpr is the lowercase extension of a file name, with its dot ("" when the name has no dot). rtrim removes from the
// end of the name every character that is not a dot (they all belong to the set of the name without its dots), so it
// stops right after the last dot. Same classification as the LIKE conditions of the search (ASCII case-insensitive).
const extExpr = `CASE WHEN instr(n.name, '.') > 0 THEN lower(substr(n.name, length(rtrim(n.name, replace(n.name, '.', ''))))) ELSE '' END`

// qKindStats counts the visible files per extension in one pass over the files (the extension is computed once per
// row, and the few hundred distinct extensions are grouped by the database); KindStats maps them to the classes.
var qKindStats = photoHidden + ` SELECT ext, COUNT(*), COALESCE(SUM(size), 0) FROM (
	  SELECT ` + extExpr + ` AS ext, n.size AS size FROM nodes n WHERE n.kind = 'file' AND ` + photoVisible + `) GROUP BY ext`

// KindStats implements domain.BrowseStore.
func (d *SpaceDB) KindStats(ctx context.Context) ([]domain.KindStat, error) {
	rows, err := d.reader.QueryContext(ctx, qKindStats)
	if err != nil {
		return nil, fmt.Errorf("count files per kind: %w", err)
	}
	defer rows.Close()
	index := map[string]int{}
	var out []domain.KindStat
	for rows.Next() {
		var ext string
		var count, bytes int64
		if err := rows.Scan(&ext, &count, &bytes); err != nil {
			return nil, fmt.Errorf("scan kind stat: %w", err)
		}
		kind := domain.FileKindOfExt(ext)
		i, ok := index[kind]
		if !ok {
			i = len(out)
			index[kind] = i
			out = append(out, domain.KindStat{Kind: kind})
		}
		out[i].Count += count
		out[i].Bytes += bytes
	}
	return out, rows.Err()
}

// ListBrowse implements domain.BrowseStore. The order (mtime, id) is the one of the partial index nodes_file_mtime, so
// a page reads the index from the cursor and stops after limit matches whatever the size of the space.
func (d *SpaceDB) ListBrowse(ctx context.Context, pos *domain.BrowsePos, limit int, f domain.BrowseFilter) ([]domain.BrowseEntry, error) {
	if !domain.ValidBrowseKind(f.Kind) {
		return nil, fmt.Errorf("unknown kind %q: %w", f.Kind, domain.ErrInvalid)
	}
	if limit <= 0 {
		return nil, nil
	}
	var (
		with  = photoHidden
		where = `n.kind = 'file' AND ` + photoVisible + ` ` + kindConds[f.Kind]
		args  []any
	)
	if f.Folder != nil {
		id, err := d.folderID(ctx, *f.Folder)
		if err != nil {
			return nil, err
		}
		if f.Recursive {
			with += scopeTree
			where += scopeCond
		} else {
			where += ` AND n.parent_id = ?`
		}
		args = append(args, id)
	}
	if f.ExcludeDecided {
		where += ` AND NOT EXISTS (SELECT 1 FROM inbox_items i WHERE i.node_uuid = n.uuid AND i.status <> 'pending')`
	}
	if pos != nil {
		if pos.Inclusive {
			where += ` AND n.mtime <= ?`
			args = append(args, pos.Mtime)
		} else {
			where += ` AND (n.mtime < ? OR (n.mtime = ? AND n.id < ?))`
			args = append(args, pos.Mtime, pos.Mtime, pos.ID)
		}
	}
	args = append(args, limit)
	q := with + ` SELECT ` + nodeColumnsN + `, EXISTS (SELECT 1 FROM favorites fv WHERE fv.node_uuid = n.uuid)
	  FROM nodes n WHERE ` + where + ` ORDER BY n.mtime DESC, n.id DESC LIMIT ?`
	rows, err := d.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("browse files: %w", err)
	}
	var out []domain.BrowseEntry
	for rows.Next() {
		var fav int
		n, err := scanNode(extraScanner{rows, []any{&fav}})
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan file: %w", err)
		}
		out = append(out, domain.BrowseEntry{Node: n, Favorite: fav != 0})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if err := d.fillBrowse(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// fillBrowse adds the paths (one ancestry lookup per distinct folder) and the media rows (one query) to the entries.
func (d *SpaceDB) fillBrowse(ctx context.Context, es []domain.BrowseEntry) error {
	dirs := map[int64]string{}
	var mediaUUIDs []string
	for i := range es {
		n := es[i].Node
		var parent int64
		if n.ParentID != nil {
			parent = *n.ParentID
		}
		dir, ok := dirs[parent]
		if !ok {
			p, _, err := d.pathOf(ctx, parent) // "" for the root of the space
			if err != nil {
				return err
			}
			dir, dirs[parent] = p, p
		}
		es[i].Path = path.Join(dir, n.Name)
		if _, _, isMedia := domain.MediaTypeOf(n.Name); isMedia {
			mediaUUIDs = append(mediaUUIDs, n.UUID)
		}
	}
	if len(mediaUUIDs) == 0 {
		return nil
	}
	b, _ := json.Marshal(mediaUUIDs)
	rows, err := d.reader.QueryContext(ctx, `SELECT `+mediaColumns+` FROM media m WHERE m.node_uuid IN (SELECT value FROM json_each(?))`, string(b))
	if err != nil {
		return fmt.Errorf("read media of files: %w", err)
	}
	defer rows.Close()
	byUUID := map[string]domain.MediaInfo{}
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return fmt.Errorf("scan media: %w", err)
		}
		byUUID[m.NodeUUID] = m
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range es {
		if m, ok := byUUID[es[i].Node.UUID]; ok {
			es[i].Media = &m
		}
	}
	return nil
}
