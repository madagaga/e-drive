package sqlite

// TODO: migrate these hand-written queries to sqlc (not installed yet).
const (
	spaceColumns = `id, name, driver, root, layout, read_only, status, db_path, last_scan_at, created_at, scan_interval, fs_id`

	qInsertSpace = `INSERT INTO spaces (` + spaceColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	qGetSpace    = `SELECT ` + spaceColumns + ` FROM spaces WHERE id = ?`
	qGetSpaceBy  = `SELECT ` + spaceColumns + ` FROM spaces WHERE name = ?`
	qListSpaces  = `SELECT ` + spaceColumns + ` FROM spaces ORDER BY name`
	qSpaceStatus = `UPDATE spaces SET status = ? WHERE id = ?`
	qSpaceScan   = `UPDATE spaces SET last_scan_at = ? WHERE id = ?`
	qSpaceIntvl  = `UPDATE spaces SET scan_interval = ? WHERE id = ?`
	qSpaceFsID   = `UPDATE spaces SET fs_id = ? WHERE id = ?`
	qSpaceDBPath = `UPDATE spaces SET db_path = ? WHERE id = ?`
)
