package domain

import (
	"context"
	"time"
)

// Hit is a node found by a search or listed as a favourite, with its location.
type Hit struct {
	Node Node
	// Path is the logical path of the node in its space, without leading slash ("a/b/c.txt").
	Path string
	// Rank is the relevance (lower is better): SQLite bm25, which is negative, or a positive constant when the text is
	// only found inside a word of the name. 0 for favourites.
	Rank float64
	// Favorite reports whether the node is a favourite.
	Favorite bool
	// FavoritedAt is when the node was made a favourite (zero for search hits).
	FavoritedAt time.Time
	// Match says what matched: MatchName or MatchContent ("" for favourites).
	Match string
	// Snippet is a piece of the matching text for a content hit; the matching words are wrapped
	// in SnippetOpen and SnippetClose. It never contains markup of its own meaning: clients must
	// escape it and only turn the two markers into highlights.
	Snippet string
}

// What a search hit matched.
const (
	MatchName    = "name"
	MatchContent = "content"
)

// Highlight markers of Hit.Snippet (control characters, which extraction strips from the text).
const (
	SnippetOpen  = "\x02"
	SnippetClose = "\x03"
)

// Search kinds (filters on the type of the node).
const (
	KindFilterDocuments = "documents"
	KindFilterImages    = "images"
	KindFilterVideos    = "videos"
	KindFilterFolders   = "folders"
	// KindFilterAudio, KindFilterArchives and KindFilterOther complete the file classes (see FileKindOf): "other" is
	// every file that is none of documents, images, videos, audio or archives.
	KindFilterAudio    = "audio"
	KindFilterArchives = "archives"
	KindFilterOther    = "other"
	// KindFilterMedia is the pictures and the videos together (what Photos shows).
	KindFilterMedia = "media"
)

// ValidSearchKind reports whether k is an accepted search kind ("" = any).
func ValidSearchKind(k string) bool {
	switch k {
	case "", KindFilterDocuments, KindFilterImages, KindFilterVideos, KindFilterFolders, KindFilterMedia,
		KindFilterAudio, KindFilterArchives, KindFilterOther:
		return true
	}
	return false
}

// SearchQuery is a search over one space.
type SearchQuery struct {
	Text string
	// Kind restricts the type of the nodes (see the KindFilter constants), "" = any.
	Kind string
	// Folder, when not nil, restricts the search to that folder (logical path, "" or "/" for the root) and its
	// subfolders. ErrNotFound when the folder does not exist.
	Folder *string
	Limit  int
	// Content also searches the extracted text of the documents; name hits come first.
	Content bool
}

// SearchStore searches the names (and the extracted text) of the nodes of one space.
type SearchStore interface {
	// Search returns up to q.Limit visible hits: first those whose name matches, then (when q.Content)
	// those whose text matches, each group best first. A node is reported once, as a name hit when
	// both match. Same query rules as SearchNodes.
	Search(ctx context.Context, q SearchQuery) ([]Hit, error)
	// SearchNodes returns up to limit visible nodes (not tombstoned, not below a
	// tombstone) whose name matches the free-text query, best first. The query is
	// plain user text: it is sanitised by the store, never interpreted as syntax.
	// Every word is a prefix match, or for names a match anywhere when it is not too short, and all words must match. A query without any
	// searchable word returns nothing.
	SearchNodes(ctx context.Context, query string, limit int) ([]Hit, error)
}

// FavoriteStore persists the favourites of one space, keyed by node uuid.
type FavoriteStore interface {
	// SetFavorite marks the node as favourite (idempotent). ErrNotFound if no
	// visible node has that uuid.
	SetFavorite(ctx context.Context, nodeUUID string, at time.Time) error
	// UnsetFavorite removes the mark (idempotent).
	UnsetFavorite(ctx context.Context, nodeUUID string) error
	// ListFavorites returns the visible favourites, most recently added first.
	ListFavorites(ctx context.Context) ([]Hit, error)
	// FavoritesIn returns the uuids of the favourites among the visible children of a folder.
	FavoritesIn(ctx context.Context, parentID int64) (map[string]bool, error)
}
