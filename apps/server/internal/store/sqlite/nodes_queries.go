package sqlite

// TODO: migrate these hand-written queries to sqlc (not installed yet).
const (
	nodeColumns = `id, uuid, parent_id, kind, name, size, mtime, content_hash, created_at, updated_at, file_id, quick_hash, missing_since`

	qNodeRoot = `SELECT ` + nodeColumns + ` FROM nodes WHERE parent_id IS NULL`
	// qNodeChild also returns tombstoned nodes: scans must see them to revive them.
	qNodeChild    = `SELECT ` + nodeColumns + ` FROM nodes WHERE parent_id = ? AND name = ?`
	qNodeChildren = `SELECT ` + nodeColumns + ` FROM nodes WHERE parent_id = ? AND missing_since IS NULL ORDER BY name`
	qNodeInsert   = `INSERT INTO nodes (uuid, parent_id, kind, name, size, mtime, created_at, updated_at, file_id, quick_hash)
	                 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	qNodeUpdate  = `UPDATE nodes SET size = ?, mtime = ?, updated_at = ?, file_id = ?, quick_hash = ?, missing_since = NULL WHERE id = ?`
	qNodeIdent   = `UPDATE nodes SET file_id = ?, quick_hash = ?, missing_since = NULL WHERE id = ?`
	qNodeMove    = `UPDATE nodes SET parent_id = ?, name = ?, size = ?, mtime = ?, updated_at = ?, file_id = ?, quick_hash = ?, missing_since = NULL WHERE id = ?`
	qNodeMissing = `UPDATE nodes SET missing_since = ? WHERE id = ? AND missing_since IS NULL`
	// qNodeAllMiss: the tombstones and everything below them (a tombstoned folder keeps its children attached).
	qNodeAllMiss = `WITH RECURSIVE m(id) AS (
	                   SELECT id FROM nodes WHERE missing_since IS NOT NULL
	                   UNION
	                   SELECT n.id FROM nodes n JOIN m ON n.parent_id = m.id)
	                 SELECT ` + nodeColumns + ` FROM nodes WHERE id IN (SELECT id FROM m)`
	qNodeSubtree = `WITH RECURSIVE sub(id) AS (
	                   SELECT id FROM nodes WHERE parent_id = ?
	                   UNION ALL
	                   SELECT n.id FROM nodes n JOIN sub s ON n.parent_id = s.id)
	                 SELECT id FROM sub`
	qNodeByIDs       = `SELECT ` + nodeColumns + ` FROM nodes WHERE id IN `
	qNodeDelete      = `DELETE FROM nodes WHERE id = ?`
	qNodeDeleteChild = `DELETE FROM nodes WHERE parent_id = ? AND name = ? AND id <> ?`
	qNodeSetUUID     = `UPDATE nodes SET uuid = ? WHERE id = ?`
	qNodeCount       = `SELECT COUNT(*) FROM nodes WHERE parent_id IS NOT NULL`
)
