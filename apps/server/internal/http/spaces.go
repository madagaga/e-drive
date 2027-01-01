package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	nethttp "net/http"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/inbox"
	"e-drive/internal/space"
	"e-drive/internal/storage"
)

// SpaceService is what the HTTP layer needs from the space use cases.
type SpaceService interface {
	Create(ctx context.Context, name, root string) (domain.Space, error)
	List(ctx context.Context) ([]domain.Space, error)
	// Capacities measures the disks of the active spaces; a space is left out when its figure is unavailable.
	// It does not wait for a slow disk.
	Capacities(ctx context.Context, spaces []domain.Space) map[string]domain.Capacity
	// Mounts lists the folders of the data directory that can be adopted as spaces.
	Mounts(ctx context.Context) ([]space.Mount, error)
	// Browse lists a folder, reconciling it with the disk first when the mini-scan is enabled.
	Browse(ctx context.Context, id, p string) (domain.Listing, error)
	BrowseWith(ctx context.Context, id, p string, opts domain.BrowseOptions) (domain.Listing, error)
	ScanPath(ctx context.Context, id string, req domain.ScanRequest) (domain.ScanStats, error)
	ScanStatus(ctx context.Context, id string) (domain.ScanStatus, error)
	SetScanInterval(ctx context.Context, id string, d time.Duration) (domain.Space, error)
	// Remove forgets an offline space (index, favourites, links, ...) without touching any file; ErrSpaceOnline otherwise.
	Remove(ctx context.Context, id string) error
	Mkdir(ctx context.Context, id, parent, name string, allowCaseCollision bool) (domain.Node, error)
	OpenFile(ctx context.Context, id, p string) (domain.FileContent, error)
	// Move renames and/or moves an item inside its space.
	Move(ctx context.Context, id string, req space.MoveRequest) (space.MoveResult, error)
	// Trash moves an item to the trash of its space.
	Trash(ctx context.Context, id, p string) (domain.TrashItem, error)
	ListTrash(ctx context.Context, id string) ([]domain.TrashItem, error)
	Restore(ctx context.Context, id, trashID string) (space.RestoreResult, error)
	PurgeTrashItem(ctx context.Context, id, trashID string) error
	EmptyTrash(ctx context.Context, id string) (int, error)
	// The unified trash: every space at once.
	ListAllTrash(ctx context.Context, spaceID, cursor string, limit int, text string) (space.TrashPage, error)
	SetFavorite(ctx context.Context, id, nodeID string) error
	UnsetFavorite(ctx context.Context, id, nodeID string) error
	// SetMasked hides or shows a file in the e-drive views; SetArchived archives or unarchives a picture.
	SetMasked(ctx context.Context, id, nodeID string, masked bool) error
	SetArchived(ctx context.Context, id, nodeID string, archived bool) error
	// ListVersions returns the previous versions of a file, newest first.
	ListVersions(ctx context.Context, id, nodeID string) ([]domain.FileVersion, error)
	OpenVersion(ctx context.Context, id, nodeID string, no int) (domain.FileContent, error)
	// RestoreVersion makes a version current; the current content becomes a new version.
	RestoreVersion(ctx context.Context, id, nodeID string, no int) (space.MoveResult, error)
	DeleteVersion(ctx context.Context, id, nodeID string, no int) error
	// Inbox lists what waits to be sorted in the receiving folder (or one of its subfolders), with suggestions.
	Inbox(ctx context.Context, parent string) (space.InboxResult, error)
	InboxCount(ctx context.Context) (int, error)
	// AcceptInbox moves an entry of the inbox to its destination (its suggestion when none is given).
	AcceptInbox(ctx context.Context, id, nodeID string, dest space.InboxDestination) (space.AcceptResult, error)
	// ReceivingFolder and SetReceivingFolder read and change the setting of the receiving folder.
	ReceivingFolder(ctx context.Context) (space.ReceivingInfo, error)
	SetReceivingFolder(ctx context.Context, cfg space.ReceivingConfig) (space.ReceivingInfo, error)
	// SortingRules, SetSortingRules and PreviewRule read, replace and try the rules that suggest a destination.
	SortingRules(ctx context.Context) ([]inbox.Rule, error)
	SetSortingRules(ctx context.Context, rules []inbox.Rule) ([]inbox.Rule, error)
	PreviewRule(ctx context.Context, r inbox.Rule, sample string) (space.RulePreview, error)
	DismissInbox(ctx context.Context, id, nodeID string) error
	UndoInbox(ctx context.Context, id, nodeID string) (space.MoveResult, error)
	TrashInbox(ctx context.Context, id, nodeID string) (domain.TrashItem, error)
	// StartMove moves entries to another space in the background (a persisted job).
	StartMove(ctx context.Context, srcID string, req space.CrossMoveRequest) (domain.MoveJob, error)
	GetMoveJob(ctx context.Context, id string) (domain.MoveJob, error)
	ListMoveJobs(ctx context.Context) ([]domain.MoveJob, error)
	CancelMove(ctx context.Context, id string) (domain.MoveJob, error)
}

type spaceJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Driver string `json:"driver"`
	Root   string `json:"root"`
	Layout string `json:"layout"`
	// ReadOnly is true when changes are refused; ReadOnlyReason says why ("mount", "user", or null).
	ReadOnly       bool    `json:"read_only"`
	ReadOnlyReason *string `json:"read_only_reason"`
	Status         string  `json:"status"`
	LastScanAt     *string `json:"last_scan_at"`
	CreatedAt      string  `json:"created_at"`
	// ScanInterval is a Go duration ("24h0m0s"); "0s" means no periodic scan.
	ScanInterval string `json:"scan_interval"`
	// Capacity is the size of the disk of the space; null when it is not active or the figure is unavailable.
	Capacity *capacityJSON `json:"capacity"`
}

type capacityJSON struct {
	TotalBytes int64 `json:"total_bytes"`
	FreeBytes  int64 `json:"free_bytes"`
}

// spaceViews renders spaces with the capacity of their disks.
func (d Deps) spaceViews(ctx context.Context, spaces ...domain.Space) []spaceJSON {
	caps := d.Spaces.Capacities(ctx, spaces)
	out := make([]spaceJSON, 0, len(spaces))
	for _, s := range spaces {
		j := toSpaceJSON(s)
		if c, ok := caps[s.ID]; ok {
			j.Capacity = &capacityJSON{TotalBytes: c.TotalBytes, FreeBytes: c.FreeBytes}
		}
		out = append(out, j)
	}
	return out
}

func toSpaceJSON(s domain.Space) spaceJSON {
	j := spaceJSON{
		ID: s.ID, Name: s.Name, Driver: s.Driver, Root: s.Root, Layout: s.Layout,
		ReadOnly: s.IsReadOnly(), Status: s.Status, CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339),
		ScanInterval: s.ScanInterval.String(),
	}
	if r := s.ReadOnlyReason(); r != "" {
		j.ReadOnlyReason = &r
	}
	if s.LastScanAt != nil {
		v := s.LastScanAt.UTC().Format(time.RFC3339)
		j.LastScanAt = &v
	}
	return j
}

type nodeJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Size  int64  `json:"size"`
	Mtime string `json:"mtime"`
	// Favorite is accurate in listings, search results and favourites; the responses of
	// mutations (create, move, restore) always report false.
	Favorite bool `json:"favorite"`
	// Hidden is set (listings with include_hidden only) on a node flagged as hidden or named with a leading dot.
	Hidden bool `json:"hidden,omitempty"`
	// Media is set for the images and videos of a folder listing (null otherwise).
	Media *mediaJSON `json:"media"`
}

type scanJSON struct {
	Added      int   `json:"added"`
	Updated    int   `json:"updated"`
	Removed    int   `json:"removed"`
	Missing    int   `json:"missing"`
	Moved      int   `json:"moved"`
	Unchanged  int   `json:"unchanged"`
	Pending    int   `json:"pending"`
	DurationMs int64 `json:"duration_ms"`
}

func toScanJSON(st domain.ScanStats) scanJSON {
	return scanJSON{
		Added: st.Added, Updated: st.Updated, Removed: st.Removed, Missing: st.Missing, Moved: st.Moved, Unchanged: st.Unchanged,
		Pending: st.Pending, DurationMs: st.Duration.Milliseconds(),
	}
}

type scanResultJSON struct {
	Path       string `json:"path"`
	Recursive  bool   `json:"recursive"`
	FinishedAt string `json:"finished_at"`
	scanJSON
}

type scanStatusJSON struct {
	Running    bool            `json:"running"`
	Path       *string         `json:"path"`
	Recursive  *bool           `json:"recursive"`
	StartedAt  *string         `json:"started_at"`
	LastResult *scanResultJSON `json:"last_result"`
	LastError  *string         `json:"last_error"`
}

// registerSpaces adds the space routes (all protected by the authz middleware).
func (d Deps) registerSpaces(mux *nethttp.ServeMux) {
	mux.HandleFunc("POST /api/spaces", d.createSpace)
	mux.HandleFunc("GET /api/spaces", d.listSpaces)
	mux.HandleFunc("GET /api/mounts", d.listMounts)
	mux.HandleFunc("GET /api/spaces/{id}/nodes", d.listNodes)
	mux.HandleFunc("PATCH /api/spaces/{id}", d.patchSpace)
	mux.HandleFunc("DELETE /api/spaces/{id}", d.removeSpace)
	mux.HandleFunc("POST /api/spaces/{id}/scan", d.scanSpace)
	mux.HandleFunc("GET /api/spaces/{id}/scan/status", d.scanStatus)
	mux.HandleFunc("POST /api/spaces/{id}/folders", d.createFolder)
	mux.HandleFunc("GET /api/spaces/{id}/files", d.downloadFile)
	mux.HandleFunc("PATCH /api/spaces/{id}/nodes", d.moveNode)
	mux.HandleFunc("DELETE /api/spaces/{id}/nodes", d.trashNode)
	mux.HandleFunc("GET /api/spaces/{id}/trash", d.listTrash)
	mux.HandleFunc("DELETE /api/spaces/{id}/trash", d.emptyTrash)
	mux.HandleFunc("POST /api/spaces/{id}/trash/{trashId}/restore", d.restoreTrash)
	mux.HandleFunc("DELETE /api/spaces/{id}/trash/{trashId}", d.purgeTrash)
	d.registerUnifiedTrash(mux)
	mux.HandleFunc("PUT /api/spaces/{id}/favorites/{nodeId}", d.setFavorite)
	mux.HandleFunc("DELETE /api/spaces/{id}/favorites/{nodeId}", d.unsetFavorite)
	mux.HandleFunc("GET /api/spaces/{id}/nodes/{nodeId}/versions", d.listVersions)
	mux.HandleFunc("GET /api/spaces/{id}/nodes/{nodeId}/versions/{v}/content", d.downloadVersion)
	mux.HandleFunc("POST /api/spaces/{id}/nodes/{nodeId}/versions/{v}/restore", d.restoreVersion)
	mux.HandleFunc("DELETE /api/spaces/{id}/nodes/{nodeId}/versions/{v}", d.deleteVersion)
	d.registerInbox(mux)
	d.registerMoves(mux)
	if d.Media != nil {
		d.registerMedia(mux)
	}
}

type versionJSON struct {
	VersionNo int    `json:"version_no"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

// versionNo parses the {v} path value; a malformed one is a 404 like an unknown version.
func versionNo(r *nethttp.Request) (int, error) {
	n, err := strconv.Atoi(r.PathValue("v"))
	if err != nil || n < 1 {
		return 0, fmt.Errorf("version %q: %w", r.PathValue("v"), domain.ErrNotFound)
	}
	return n, nil
}

func (d Deps) listVersions(w nethttp.ResponseWriter, r *nethttp.Request) {
	vs, err := d.Spaces.ListVersions(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]versionJSON, 0, len(vs))
	for _, v := range vs {
		out = append(out, versionJSON{VersionNo: v.VersionNo, Size: v.Size, CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339Nano)})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) downloadVersion(w nethttp.ResponseWriter, r *nethttp.Request) {
	no, err := versionNo(r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	fc, err := d.Spaces.OpenVersion(r.Context(), r.PathValue("id"), r.PathValue("nodeId"), no)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	serveFile(w, r, fc)
}

func (d Deps) restoreVersion(w nethttp.ResponseWriter, r *nethttp.Request) {
	no, err := versionNo(r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	res, err := d.Spaces.RestoreVersion(r.Context(), r.PathValue("id"), r.PathValue("nodeId"), no)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, nodeJSON{
		ID: res.Node.UUID, Name: res.Node.Name, Path: "/" + res.Path, Kind: res.Node.Kind, Size: res.Node.Size,
		Mtime: res.Node.Mtime.UTC().Format(time.RFC3339Nano),
	})
}

func (d Deps) deleteVersion(w nethttp.ResponseWriter, r *nethttp.Request) {
	no, err := versionNo(r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := d.Spaces.DeleteVersion(r.Context(), r.PathValue("id"), r.PathValue("nodeId"), no); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) setFavorite(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Spaces.SetFavorite(r.Context(), r.PathValue("id"), r.PathValue("nodeId")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) unsetFavorite(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Spaces.UnsetFavorite(r.Context(), r.PathValue("id"), r.PathValue("nodeId")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

type trashJSON struct {
	ID           string `json:"id"`
	NodeID       string `json:"node_id"`
	OriginalPath string `json:"original_path"`
	Name         string `json:"name"`
	IsDir        bool   `json:"is_dir"`
	Size         int64  `json:"size"`
	TrashedAt    string `json:"trashed_at"`
	PurgeAfter   string `json:"purge_after"`
}

func toTrashJSON(it domain.TrashItem) trashJSON {
	return trashJSON{
		ID: it.ID, NodeID: it.NodeUUID, OriginalPath: "/" + it.OriginalPath, Name: it.Name, IsDir: it.IsDir, Size: it.Size,
		TrashedAt: it.TrashedAt.UTC().Format(time.RFC3339), PurgeAfter: it.PurgeAfter.UTC().Format(time.RFC3339),
	}
}

func (d Deps) moveNode(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Path               string  `json:"path"`
		Name               *string `json:"name"`
		ParentPath         *string `json:"parent_path"`
		SpaceID            string  `json:"space_id"` // destination space
		AllowCaseCollision bool    `json:"allow_case_collision"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	res, err := d.Spaces.Move(r.Context(), r.PathValue("id"), space.MoveRequest{
		Path: body.Path, Name: body.Name, ParentPath: body.ParentPath, DestSpaceID: body.SpaceID,
		AllowCaseCollision: body.AllowCaseCollision,
	})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, nodeJSON{
		ID: res.Node.UUID, Name: res.Node.Name, Path: "/" + res.Path, Kind: res.Node.Kind, Size: res.Node.Size,
		Mtime: res.Node.Mtime.UTC().Format(time.RFC3339Nano),
	})
}

func (d Deps) trashNode(w nethttp.ResponseWriter, r *nethttp.Request) {
	it, err := d.Spaces.Trash(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toTrashJSON(it))
}

func (d Deps) listTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	items, err := d.Spaces.ListTrash(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]trashJSON, 0, len(items))
	for _, it := range items {
		out = append(out, toTrashJSON(it))
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) restoreTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Spaces.Restore(r.Context(), r.PathValue("id"), r.PathValue("trashId"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, nodeJSON{
		ID: res.Node.UUID, Name: res.Node.Name, Path: "/" + res.Path, Kind: res.Node.Kind, Size: res.Node.Size,
		Mtime: res.Node.Mtime.UTC().Format(time.RFC3339Nano),
	})
}

func (d Deps) purgeTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Spaces.PurgeTrashItem(r.Context(), r.PathValue("id"), r.PathValue("trashId")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) emptyTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	n, err := d.Spaces.EmptyTrash(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]int{"purged": n})
}

func (d Deps) createSpace(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Name string `json:"name"`
		Root string `json:"root"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	sp, err := d.Spaces.Create(r.Context(), body.Name, body.Root)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "space.create", SpaceID: sp.ID, Details: map[string]any{"name": sp.Name, "root": sp.Root}})
	writeJSON(w, nethttp.StatusCreated, d.spaceViews(r.Context(), sp)[0])
}

func (d Deps) listSpaces(w nethttp.ResponseWriter, r *nethttp.Request) {
	spaces, err := d.Spaces.List(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": d.spaceViews(r.Context(), spaces...)})
}

type mountJSON struct {
	Name    string  `json:"name"`
	Path    string  `json:"path"`
	SpaceID *string `json:"space_id"`
}

func (d Deps) listMounts(w nethttp.ResponseWriter, r *nethttp.Request) {
	mounts, err := d.Spaces.Mounts(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]mountJSON, 0, len(mounts))
	for _, m := range mounts {
		j := mountJSON{Name: m.Name, Path: m.Path}
		if m.SpaceID != "" {
			id := m.SpaceID
			j.SpaceID = &id
		}
		out = append(out, j)
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) listNodes(w nethttp.ResponseWriter, r *nethttp.Request) {
	p := r.URL.Query().Get("path")
	l, err := d.Spaces.BrowseWith(r.Context(), r.PathValue("id"), p, domain.BrowseOptions{IncludeHidden: r.URL.Query().Get("include_hidden") == "true"})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	dir := path.Clean("/" + p)
	items := make([]nodeJSON, 0, len(l.Nodes))
	for _, n := range l.Nodes {
		j := nodeJSON{
			ID: n.UUID, Name: n.Name, Path: path.Join(dir, n.Name), Kind: n.Kind, Size: n.Size,
			Mtime: n.Mtime.UTC().Format(time.RFC3339Nano), Favorite: l.Favorites[n.UUID], Hidden: l.Hidden[n.UUID],
		}
		if m, ok := l.Media[n.UUID]; ok {
			j.Media = toMediaJSON(m)
		}
		items = append(items, j)
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"path": dir, "items": items, "space_status": l.SpaceStatus, "refreshed": l.Refreshed,
	})
}

func (d Deps) patchSpace(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		ScanInterval *string `json:"scan_interval"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	id := r.PathValue("id")
	if body.ScanInterval == nil {
		writeError(w, nethttp.StatusBadRequest, "nothing_to_update", "nothing to update")
		return
	}
	iv, err := time.ParseDuration(*body.ScanInterval)
	if err != nil {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "scan_interval must be a duration such as 6h, 90m or 0"})
		return
	}
	sp, err := d.Spaces.SetScanInterval(r.Context(), id, iv)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, d.spaceViews(r.Context(), sp)[0])
}

func (d Deps) removeSpace(w nethttp.ResponseWriter, r *nethttp.Request) {
	id := r.PathValue("id")
	if err := d.Spaces.Remove(r.Context(), id); err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "space.remove", SpaceID: id})
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) scanSpace(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Path      string `json:"path"`
		Recursive *bool  `json:"recursive"` // default true
		Force     bool   `json:"force"`
	}
	if !d.decode(w, r, &body, true) {
		return
	}
	stats, err := d.Spaces.ScanPath(r.Context(), r.PathValue("id"), domain.ScanRequest{
		Path: body.Path, Recursive: body.Recursive == nil || *body.Recursive, Force: body.Force,
	})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toScanJSON(stats))
}

func (d Deps) scanStatus(w nethttp.ResponseWriter, r *nethttp.Request) {
	st, err := d.Spaces.ScanStatus(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := scanStatusJSON{Running: st.Running}
	if st.Running {
		out.Path, out.Recursive = &st.Path, &st.Recursive
		v := st.StartedAt.UTC().Format(time.RFC3339Nano)
		out.StartedAt = &v
	}
	if st.LastError != "" {
		out.LastError = &st.LastError
	}
	if st.Last != nil {
		out.LastResult = &scanResultJSON{
			Path: st.Last.Path, Recursive: st.Last.Recursive,
			FinishedAt: st.Last.FinishedAt.UTC().Format(time.RFC3339Nano), scanJSON: toScanJSON(st.Last.Stats),
		}
	}
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) createFolder(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		ParentPath         string `json:"parent_path"`
		Name               string `json:"name"`
		AllowCaseCollision bool   `json:"allow_case_collision"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	n, err := d.Spaces.Mkdir(r.Context(), r.PathValue("id"), body.ParentPath, body.Name, body.AllowCaseCollision)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, nodeJSON{
		ID: n.UUID, Name: n.Name, Path: path.Join("/", body.ParentPath, n.Name), Kind: n.Kind, Size: n.Size,
		Mtime: n.Mtime.UTC().Format(time.RFC3339Nano),
	})
}

func (d Deps) downloadFile(w nethttp.ResponseWriter, r *nethttp.Request) {
	fc, err := d.Spaces.OpenFile(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	serveFile(w, r, fc)
}

// serveFile streams an open file as an attachment. With inline=1 the files listed in inlineTypes (pdf,
// pictures, audio, video, text) are shown in the browser instead, with a fixed Content-Type (text as
// text/plain, never HTML); any other type is still sent as an attachment.
func serveFile(w nethttp.ResponseWriter, r *nethttp.Request, fc domain.FileContent) {
	defer fc.Content.Close()
	disposition := "attachment"
	if r.URL.Query().Get("inline") == "1" {
		if ctype, ok := inlineContentType(fc.Name); ok {
			disposition = "inline"
			w.Header().Set("Content-Type", ctype)
			if ctype == "application/pdf" {
				w.Header().Set("Content-Security-Policy", pdfCSP)
			}
		}
	}
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": fc.Name}); v != "" {
		w.Header().Set("Content-Disposition", v)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	nethttp.ServeContent(w, r, fc.Name, fc.ModTime, fc.Content) // handles Range and conditional requests
}

// decode reads a JSON body. With optional, an empty body is accepted.
func (d Deps) decode(w nethttp.ResponseWriter, r *nethttp.Request, v any, optional bool) bool {
	dec := json.NewDecoder(nethttp.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if optional && errors.Is(err, io.EOF) {
			return true
		}
		writeError(w, nethttp.StatusBadRequest, "invalid_json", "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

// fail maps domain errors to HTTP statuses. Unexpected errors are logged and
// reported as a generic 500.
func (d Deps) fail(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	status := nethttp.StatusInternalServerError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		status = nethttp.StatusNotFound
	case errors.Is(err, domain.ErrInvalid):
		status = nethttp.StatusBadRequest
	case errors.Is(err, domain.ErrConflict):
		status = nethttp.StatusConflict
	case errors.Is(err, syscall.ENOSPC):
		status = nethttp.StatusInsufficientStorage
	}
	if status == nethttp.StatusInternalServerError {
		d.Logger.ErrorContext(r.Context(), "request failed", "err", err, "request_id", RequestID(r.Context()))
		writeError(w, status, "internal", "internal error")
		return
	}
	msg := err.Error()
	if i := strings.Index(msg, "\n"); i >= 0 {
		msg = msg[:i]
	}
	body := map[string]string{"error": msg}
	if code := errorCode(err); code != "" {
		body["code"] = code
	}
	writeJSON(w, status, body)
}

// errorCode returns the machine-readable code of the typed conflicts.
func errorCode(err error) string {
	switch {
	case errors.Is(err, domain.ErrReceivingDisabled):
		return "receiving_disabled"
	case errors.Is(err, domain.ErrReceivingOffline):
		return "receiving_offline"
	case errors.Is(err, domain.ErrCaseCollision):
		return "case_collision"
	case errors.Is(err, domain.ErrCrossSpace):
		return "cross_space_not_supported"
	case errors.Is(err, domain.ErrReadOnly):
		return "read_only"
	case errors.Is(err, domain.ErrOffline):
		return "offline"
	case errors.Is(err, domain.ErrSuspended):
		return "suspended"
	case errors.Is(err, domain.ErrSpaceOnline):
		return "space_online"
	case errors.Is(err, domain.ErrScanRunning):
		return "scan_running"
	case errors.Is(err, domain.ErrNameTaken):
		return "name_taken"
	case errors.Is(err, storage.ErrInvalidPath):
		return "invalid_name"
	case errors.Is(err, syscall.ENOSPC):
		return "storage_full"
	case errors.Is(err, domain.ErrNotFound):
		return "not_found"
	case errors.Is(err, domain.ErrConflict):
		return "conflict"
	case errors.Is(err, domain.ErrInvalid):
		return "invalid"
	}
	return ""
}

// ErrorCode is the stable code of an error for the clients (empty when it has none); background jobs record it in
// their failures.
func ErrorCode(err error) string { return errorCode(err) }
