package jobs

// The kinds of jobs the instance runs, with the shape of their parameters and of their result.
const (
	// KindDuplicatesApply keeps the suggested original of every exact duplicate group that matches the filters and
	// trashes the other copies.
	KindDuplicatesApply = "duplicates.apply"
	// KindTrashRestore restores trashed items to their original place.
	KindTrashRestore = "trash.restore"
	// KindTrashPurge permanently deletes trashed items.
	KindTrashPurge = "trash.purge"
	// KindTrashEmpty permanently deletes the whole trash of every space, or of one.
	KindTrashEmpty = "trash.empty"
	// KindInboxSort accepts the suggestions of entries of the receiving folder.
	KindInboxSort = "inbox.sort"
)

const (
	// MaxFailures bounds the failures a result lists (Failed keeps the real count).
	MaxFailures = 50
	// MaxUndo bounds the trash items an undo list carries.
	MaxUndo = 5000
)

// ApplyParams are the parameters of KindDuplicatesApply.
type ApplyParams struct {
	Type  string `json:"type,omitempty"`
	Space string `json:"space,omitempty"`
}

// TrashRef designates a trashed item.
type TrashRef struct {
	SpaceID string `json:"space_id"`
	TrashID string `json:"trash_id"`
}

// TrashParams are the parameters of KindTrashRestore and KindTrashPurge.
type TrashParams struct {
	Items []TrashRef `json:"items"`
}

// EmptyParams are the parameters of KindTrashEmpty.
type EmptyParams struct {
	SpaceID string `json:"space_id,omitempty"`
}

// SortParams are the parameters of KindInboxSort: the nodes to sort.
type SortParams struct {
	Items []string `json:"items"`
}

// Failure is an item a job could not process.
type Failure struct {
	SpaceID string `json:"space_id"`
	TrashID string `json:"trash_id,omitempty"`
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
}

// SkippedSpace is a space a job could not look at (offline, suspended...).
type SkippedSpace struct {
	SpaceID string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
}

// Result is the result document of every kind of job.
type Result struct {
	// Done is the number of items processed (files trashed, items restored or purged).
	Done int `json:"done"`
	// Groups is the number of duplicate groups handled (KindDuplicatesApply).
	Groups int `json:"groups,omitempty"`
	// Bytes is the size of what was processed.
	Bytes int64 `json:"bytes,omitempty"`
	// Failed is the number of items that could not be processed; Failures lists the first of them.
	Failed   int       `json:"failed"`
	Failures []Failure `json:"failures,omitempty"`
	// Undo lists the trash items that put things back as they were (the files a duplicates job trashed), capped to
	// MaxUndo; UndoTruncated says when more were trashed.
	Undo          []TrashRef     `json:"undo,omitempty"`
	UndoTruncated bool           `json:"undo_truncated,omitempty"`
	Skipped       []SkippedSpace `json:"skipped_spaces,omitempty"`
}

// AddFailure counts a failure and lists it while there is room.
func (r *Result) AddFailure(f Failure) {
	r.Failed++
	if len(r.Failures) < MaxFailures {
		r.Failures = append(r.Failures, f)
	}
}

// AddUndo remembers a trash item to restore for an undo.
func (r *Result) AddUndo(ref TrashRef) {
	if len(r.Undo) >= MaxUndo {
		r.UndoTruncated = true
		return
	}
	r.Undo = append(r.Undo, ref)
}

// Snapshot returns a copy that is safe to encode while the job goes on.
func (r *Result) Snapshot() Result {
	c := *r
	c.Failures = append([]Failure(nil), r.Failures...)
	c.Undo = append([]TrashRef(nil), r.Undo...)
	c.Skipped = append([]SkippedSpace(nil), r.Skipped...)
	return c
}
