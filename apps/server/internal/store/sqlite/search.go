package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"e-drive/internal/domain"
)

// nodeColumnsN is nodeColumns qualified with the alias n (joins with nodes_fts).
const nodeColumnsN = `n.id, n.uuid, n.parent_id, n.kind, n.name, n.size, n.mtime, n.content_hash, n.created_at, n.updated_at, n.file_id, n.quick_hash, n.missing_since`

// nameSearchSQL and contentSearchSQL build the search statements; kind is "" or a condition on n
// built from constants (never from user input).
// scopeTree adds the folder subtree scopeCond restricts a search to; its one argument is the folder id.
const scopeTree = `, scope(id) AS (SELECT CAST(? AS INTEGER) UNION SELECT n.id FROM nodes n JOIN scope s ON n.parent_id = s.id WHERE n.kind = 'folder')`

// scopeCond keeps the nodes directly in a folder of the scope (the folder and its subfolders).
const scopeCond = ` AND n.parent_id IN (SELECT id FROM scope) `

func nameSearchSQL(kind string, scoped bool) string {
	return withScope(scoped) + ` SELECT ` + nodeColumnsN + `, bm25(nodes_fts), '',
	          EXISTS (SELECT 1 FROM favorites f WHERE f.node_uuid = n.uuid)
	        FROM nodes_fts JOIN nodes n ON n.id = nodes_fts.rowid
	        WHERE nodes_fts MATCH ? AND n.missing_since IS NULL AND n.masked_at IS NULL
	          AND n.parent_id NOT IN (SELECT id FROM masked_tree) ` + kind + `
	        ORDER BY bm25(nodes_fts), n.name, n.id LIMIT ? OFFSET ?`
}

// insideRank puts the names that only hold the text somewhere after those with a word that starts with it, whose
// bm25 is negative. Across spaces too: the hits are merged by rank.
const insideRank = "1.0"

// insideSearchSQL finds the text anywhere in the names. Its arguments are an expression for nodes_tri, then twice one
// for nodes_fts ("" when there is none): the words too short for the first are still beginnings of words.
func insideSearchSQL(kind string, scoped bool) string {
	return withScope(scoped) + ` SELECT ` + nodeColumnsN + `, ` + insideRank + `, '',
	          EXISTS (SELECT 1 FROM favorites f WHERE f.node_uuid = n.uuid)
	        FROM nodes n
	        WHERE n.id IN (SELECT rowid FROM nodes_tri WHERE nodes_tri MATCH ?)
	          AND (? = '' OR n.id IN (SELECT rowid FROM nodes_fts WHERE nodes_fts MATCH ?))
	          AND n.missing_since IS NULL AND n.masked_at IS NULL
	          AND n.parent_id NOT IN (SELECT id FROM masked_tree) ` + kind + `
	        ORDER BY n.name, n.id LIMIT ? OFFSET ?`
}

// withScope is the WITH clause of a search statement: the masked folders, and the scope when scoped.
func withScope(scoped bool) string {
	if scoped {
		return maskedTree + scopeTree
	}
	return maskedTree
}

// contentSearchSQL ranks the files whose extracted text matches. snippet() wraps the matching
// words in control characters (0x02/0x03), which the extraction strips from the text itself.
func contentSearchSQL(kind string, scoped bool) string {
	return withScope(scoped) + ` SELECT ` + nodeColumnsN + `, bm25(node_fts), snippet(node_fts, 0, char(2), char(3), '…', 14),
	          EXISTS (SELECT 1 FROM favorites f WHERE f.node_uuid = n.uuid)
	        FROM node_fts JOIN node_text t ON t.rowid = node_fts.rowid JOIN nodes n ON n.uuid = t.node_uuid
	        WHERE node_fts MATCH ? AND t.status = 'done' AND n.missing_since IS NULL AND n.masked_at IS NULL
	          AND n.parent_id NOT IN (SELECT id FROM masked_tree) ` + kind + `
	        ORDER BY bm25(node_fts), n.name, n.id LIMIT ? OFFSET ?`
}

// kindConds maps a search kind to its extra condition on the node n.
var kindConds = map[string]string{
	"":                         "",
	domain.KindFilterFolders:   `AND n.kind = 'folder'`,
	domain.KindFilterDocuments: `AND n.kind = 'file' AND ` + likeAny("n.name", domain.DocumentExtensions()),
	domain.KindFilterImages:    `AND n.kind = 'file' AND ` + likeAny("n.name", domain.MediaExtensionsOf(domain.MediaImage)),
	domain.KindFilterVideos:    `AND n.kind = 'file' AND ` + likeAny("n.name", domain.MediaExtensionsOf(domain.MediaVideo)),
	domain.KindFilterMedia:     `AND n.kind = 'file' AND ` + likeAny("n.name", append(domain.MediaExtensionsOf(domain.MediaImage), domain.MediaExtensionsOf(domain.MediaVideo)...)),
	domain.KindFilterAudio:     `AND n.kind = 'file' AND ` + likeAny("n.name", domain.AudioExtensions()),
	domain.KindFilterArchives:  `AND n.kind = 'file' AND ` + likeAny("n.name", domain.ArchiveExtensions()),
	domain.KindFilterOther:     `AND n.kind = 'file' AND NOT ` + likeAny("n.name", allClassExtensions()),
}

// allClassExtensions lists the extensions of every class but "other".
func allClassExtensions() []string {
	var out []string
	for _, c := range domain.FileClasses {
		out = append(out, domain.FileClassExtensions(c)...)
	}
	return out
}

// scopedSuffix marks, in the statement maps, the variants restricted to a folder subtree.
const scopedSuffix = "@scope"

var (
	searchSQLNames  = map[string]string{}
	searchSQLTexts  = map[string]string{}
	searchSQLInside = map[string]string{}
)

func init() {
	for k, c := range kindConds {
		searchSQLNames[k] = nameSearchSQL(c, false)
		searchSQLTexts[k] = contentSearchSQL(c, false)
		searchSQLInside[k] = insideSearchSQL(c, false)
		searchSQLNames[k+scopedSuffix] = nameSearchSQL(c+scopeCond, true)
		searchSQLTexts[k+scopedSuffix] = contentSearchSQL(c+scopeCond, true)
		searchSQLInside[k+scopedSuffix] = insideSearchSQL(c+scopeCond, true)
	}
}

const (
	// qNodeAncestry returns the chain from the root to the node (inclusive).
	qNodeAncestry = `WITH RECURSIVE anc(id, parent_id, name, missing_since, depth) AS (
	                   SELECT id, parent_id, name, missing_since, 0 FROM nodes WHERE id = ?
	                   UNION ALL
	                   SELECT n.id, n.parent_id, n.name, n.missing_since, a.depth + 1 FROM nodes n JOIN anc a ON n.id = a.parent_id)
	                 SELECT name, missing_since FROM anc ORDER BY depth DESC`
	qFavInsert = `INSERT INTO favorites (node_uuid, created_at) VALUES (?, ?) ON CONFLICT (node_uuid) DO NOTHING`
	qFavDelete = `DELETE FROM favorites WHERE node_uuid = ?`
	qFavNode   = `SELECT 1 FROM nodes WHERE uuid = ? AND parent_id IS NOT NULL AND missing_since IS NULL`
	qFavList   = maskedTree + ` SELECT ` + nodeColumnsN + `, f.created_at
	              FROM favorites f JOIN nodes n ON n.uuid = f.node_uuid
	              WHERE n.missing_since IS NULL AND n.masked_at IS NULL AND n.parent_id IS NOT NULL AND n.parent_id NOT IN (SELECT id FROM masked_tree)
	              ORDER BY f.created_at DESC, n.name, n.id`
	qFavIn = `SELECT n.uuid FROM nodes n JOIN favorites f ON f.node_uuid = n.uuid
	          WHERE n.parent_id = ? AND n.missing_since IS NULL`
)

// maxSearchTerms bounds the number of words of a query (the rest is ignored).
const maxSearchTerms = 8

// searchWords cuts free user text into its words (at most maxSearchTerms).
func searchWords(q string) []string {
	words := strings.FieldsFunc(q, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	if len(words) > maxSearchTerms {
		words = words[:maxSearchTerms]
	}
	return words
}

// ftsQuery turns free user text into a safe FTS5 expression: the text is cut
// into words (runs of letters, digits and combining marks, which is also how the
// unicode61 tokenizer sees names), and every word becomes a quoted prefix term;
// all must match. Quoting neutralises FTS syntax (NEAR, AND, OR, NOT, column
// filters, parentheses, "-", "*", ...). It returns "" when there is no word.
func ftsQuery(q string) string { return prefixExpr(searchWords(q)) }

func prefixExpr(words []string) string {
	terms := make([]string, len(words))
	for i, w := range words {
		terms[i] = `"` + w + `"*` // a word cannot contain a quote
	}
	return strings.Join(terms, " ")
}

// trigramLen is the shortest text nodes_tri can find.
const trigramLen = 3

// longEnough reports whether nodes_tri can find a word. It ignores the combining marks, so they do not count.
func longEnough(word string) bool {
	n := 0
	for _, r := range word {
		if !unicode.IsMark(r) {
			n++
		}
	}
	return n >= trigramLen
}

// insideQuery is ftsQuery for insideSearchSQL: the words to find anywhere in a name, and the ones too short for that.
// inside is "" when no word is long enough.
func insideQuery(q string) (inside, short string) {
	var long, rest []string
	for _, w := range searchWords(q) {
		if longEnough(w) {
			long = append(long, `"`+w+`"`)
		} else {
			rest = append(rest, w)
		}
	}
	return strings.Join(long, " "), prefixExpr(rest)
}

// extraScanner appends destinations to a row scan (columns selected after the node columns).
type extraScanner struct {
	row   scanner
	extra []any
}

func (e extraScanner) Scan(dest ...any) error { return e.row.Scan(append(dest, e.extra...)...) }

type candidate struct {
	node    domain.Node
	rank    float64
	snippet string
	fav     bool
}

// SearchNodes implements domain.SearchStore: the name search alone.
func (d *SpaceDB) SearchNodes(ctx context.Context, query string, limit int) ([]domain.Hit, error) {
	return d.Search(ctx, domain.SearchQuery{Text: query, Limit: limit})
}

// Search implements domain.SearchStore with SQLite FTS5: the names with a word that starts with the text, those that
// hold it anywhere, then the extracted text.
func (d *SpaceDB) Search(ctx context.Context, q domain.SearchQuery) ([]domain.Hit, error) {
	expr := ftsQuery(q.Text)
	if expr == "" || q.Limit <= 0 {
		return nil, nil
	}
	if _, ok := searchSQLNames[q.Kind]; !ok {
		return nil, fmt.Errorf("unknown search kind %q: %w", q.Kind, domain.ErrInvalid)
	}
	key := q.Kind
	var pre []any
	if q.Folder != nil {
		id, err := d.folderID(ctx, *q.Folder)
		if err != nil {
			return nil, err
		}
		key += scopedSuffix
		pre = []any{id}
	}
	seen := map[string]struct{}{}
	out, err := d.collectHits(ctx, searchSQLNames[key], append(pre, expr), q.Limit, domain.MatchName, seen)
	if err != nil {
		return nil, err
	}
	if inside, short := insideQuery(q.Text); inside != "" && len(out) < q.Limit {
		more, err := d.collectHits(ctx, searchSQLInside[key], append(pre, inside, short, short), q.Limit-len(out), domain.MatchName, seen)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	// Folders and pictures have no text: only documents (or everything) are looked up in it.
	if q.Content && len(out) < q.Limit && (q.Kind == "" || q.Kind == domain.KindFilterDocuments) {
		more, err := d.collectHits(ctx, searchSQLTexts[key], append(pre, expr), q.Limit-len(out), domain.MatchContent, seen)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

// collectHits runs a search statement page after page until limit visible hits that are not in seen
// are found. A node below a tombstoned folder is not tombstoned itself, so candidates are checked in
// Go (pathOf).
func (d *SpaceDB) collectHits(ctx context.Context, stmt string, args []any, limit int, match string, seen map[string]struct{}) ([]domain.Hit, error) {
	pageSize := max(limit*2, 20)
	var out []domain.Hit
	for page := 0; page < 20 && len(out) < limit; page++ {
		cands, err := d.searchPage(ctx, stmt, args, pageSize, page*pageSize)
		if err != nil {
			return nil, err
		}
		for _, c := range cands {
			if _, dup := seen[c.node.UUID]; dup {
				continue
			}
			p, hidden, err := d.pathOf(ctx, c.node.ID)
			if err != nil {
				return nil, err
			}
			if hidden {
				continue
			}
			seen[c.node.UUID] = struct{}{}
			out = append(out, domain.Hit{Node: c.node, Path: p, Rank: c.rank, Favorite: c.fav, Match: match, Snippet: c.snippet})
			if len(out) == limit {
				break
			}
		}
		if len(cands) < pageSize {
			break
		}
	}
	return out, nil
}

func (d *SpaceDB) searchPage(ctx context.Context, stmt string, args []any, limit, offset int) ([]candidate, error) {
	rows, err := d.reader.QueryContext(ctx, stmt, append(append([]any(nil), args...), limit, offset)...)
	if err != nil {
		return nil, fmt.Errorf("search nodes: %w", err)
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		var c candidate
		var fav int
		c.node, err = scanNode(extraScanner{rows, []any{&c.rank, &c.snippet, &fav}})
		if err != nil {
			return nil, fmt.Errorf("scan search hit: %w", err)
		}
		c.fav = fav != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// pathOf returns the logical path of a node and whether it is hidden (the node
// or one of its ancestors is tombstoned, or the chain is broken).
func (d *SpaceDB) pathOf(ctx context.Context, id int64) (string, bool, error) {
	rows, err := d.reader.QueryContext(ctx, qNodeAncestry, id)
	if err != nil {
		return "", false, fmt.Errorf("resolve path: %w", err)
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var name string
		var missing sql.NullInt64
		if err := rows.Scan(&name, &missing); err != nil {
			return "", false, err
		}
		if missing.Valid {
			return "", true, nil
		}
		if name != "" { // the root has an empty name
			parts = append(parts, name)
		}
	}
	if err := rows.Err(); err != nil {
		return "", false, err
	}
	if len(parts) == 0 {
		return "", true, nil
	}
	return strings.Join(parts, "/"), false, nil
}

// SetFavorite implements domain.FavoriteStore.
func (d *SpaceDB) SetFavorite(ctx context.Context, nodeUUID string, at time.Time) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		var one int
		if err := tx.QueryRowContext(ctx, qFavNode, nodeUUID).Scan(&one); errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("node %q: %w", nodeUUID, domain.ErrNotFound)
		} else if err != nil {
			return fmt.Errorf("query node: %w", err)
		}
		if _, err := tx.ExecContext(ctx, qFavInsert, nodeUUID, formatTime(at)); err != nil {
			return fmt.Errorf("set favorite: %w", err)
		}
		return nil
	})
}

// UnsetFavorite implements domain.FavoriteStore.
func (d *SpaceDB) UnsetFavorite(ctx context.Context, nodeUUID string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qFavDelete, nodeUUID); err != nil {
			return fmt.Errorf("unset favorite: %w", err)
		}
		return nil
	})
}

// ListFavorites implements domain.FavoriteStore.
func (d *SpaceDB) ListFavorites(ctx context.Context) ([]domain.Hit, error) {
	rows, err := d.reader.QueryContext(ctx, qFavList)
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}
	var hits []domain.Hit
	for rows.Next() {
		var created string
		n, err := scanNode(extraScanner{rows, []any{&created}})
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan favorite: %w", err)
		}
		h := domain.Hit{Node: n, Favorite: true}
		h.FavoritedAt, _ = time.Parse(time.RFC3339Nano, created)
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := hits[:0]
	for _, h := range hits {
		p, hidden, err := d.pathOf(ctx, h.Node.ID)
		if err != nil {
			return nil, err
		}
		if hidden {
			continue
		}
		h.Path = p
		out = append(out, h)
	}
	return out, nil
}

// FavoritesIn implements domain.FavoriteStore.
func (d *SpaceDB) FavoritesIn(ctx context.Context, parentID int64) (map[string]bool, error) {
	rows, err := d.reader.QueryContext(ctx, qFavIn, parentID)
	if err != nil {
		return nil, fmt.Errorf("list folder favorites: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out[u] = true
	}
	return out, rows.Err()
}
