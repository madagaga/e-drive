package http

import (
	"context"
	"fmt"
	nethttp "net/http"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/domain"
	"e-drive/internal/jobs"
)

// DuplicatesService is what the HTTP layer needs from the duplicates service.
type DuplicatesService interface {
	List(ctx context.Context, req dedup.ListRequest) (dedup.Page, error)
	Summary() dedup.Summary
	Keep(ctx context.Context, groupID string, keep []domain.NodeRef) (dedup.KeepResult, error)
	// TrashAll moves every copy of a group to the trash (none kept).
	TrashAll(ctx context.Context, groupID string) (dedup.KeepResult, error)
	Dismiss(ctx context.Context, groupID string) error
	ApplySuggestions(ctx context.Context, req dedup.BatchRequest) (dedup.BatchResult, error)
	// Forget removes files from the current groups right away (they were hidden).
	Forget(refs []domain.NodeRef)
	ListHidden(ctx context.Context, limit int) ([]dedup.Hidden, error)
}

func (d Deps) registerDuplicates(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/duplicates", d.listDuplicates)
	mux.HandleFunc("GET /api/duplicates/summary", d.duplicatesSummary)
	mux.HandleFunc("POST /api/duplicates/apply-suggestions", d.applySuggestions)
	mux.HandleFunc("POST /api/duplicates/{groupId}/keep", d.keepDuplicate)
	mux.HandleFunc("POST /api/duplicates/{groupId}/trash", d.trashDuplicateGroup)
	mux.HandleFunc("POST /api/duplicates/{groupId}/dismiss", d.dismissDuplicate)
	mux.HandleFunc("GET /api/hidden", d.listHidden)
	if d.Spaces != nil {
		mux.HandleFunc("POST /api/nodes/mask", d.flagNodes(true, func(ctx context.Context, sp, id string) error { return d.Spaces.SetMasked(ctx, sp, id, true) }))
		mux.HandleFunc("POST /api/nodes/unmask", d.flagNodes(false, func(ctx context.Context, sp, id string) error { return d.Spaces.SetMasked(ctx, sp, id, false) }))
		mux.HandleFunc("POST /api/nodes/archive", d.flagNodes(false, func(ctx context.Context, sp, id string) error { return d.Spaces.SetArchived(ctx, sp, id, true) }))
		mux.HandleFunc("POST /api/nodes/unarchive", d.flagNodes(false, func(ctx context.Context, sp, id string) error { return d.Spaces.SetArchived(ctx, sp, id, false) }))
	}
}

type dupMemberJSON struct {
	SpaceID   string     `json:"space_id"`
	SpaceName string     `json:"space_name"`
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	Size      int64      `json:"size"`
	Mtime     string     `json:"mtime"`
	Width     *int       `json:"width"`
	Height    *int       `json:"height"`
	TakenAt   *string    `json:"taken_at"`
	Camera    *string    `json:"camera"`
	HasGPS    bool       `json:"has_gps"`
	Media     *mediaJSON `json:"media"`
	Favorite  bool       `json:"favorite"`
	// Albums is the number of albums that contain the file.
	Albums int `json:"albums"`
	// Suggested marks the original to keep; Reason says why, on that member only.
	Suggested bool    `json:"suggested"`
	Reason    *string `json:"reason"`
	// ReasonCode is the stable code of Reason (null when there is none), for translation.
	ReasonCode *string `json:"reason_code"`
}

type dupGroupJSON struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Class string `json:"class"`
	// Size is the size of every copy (exact groups), 0 for similar groups.
	Size             int64 `json:"size"`
	ReclaimableBytes int64 `json:"reclaimable_bytes"`
	// Similarity is the lowest similarity between two members in percent (similar groups), null otherwise.
	Similarity  *int            `json:"similarity"`
	SuggestedID string          `json:"suggested_id"`
	Members     []dupMemberJSON `json:"members"`
}

func toDupGroupJSON(v dedup.GroupView) dupGroupJSON {
	g := dupGroupJSON{ID: v.ID, Kind: v.Kind, Class: v.Class, Size: v.Group.Size, ReclaimableBytes: v.Reclaimable,
		Members: make([]dupMemberJSON, 0, len(v.Members))}
	if v.Kind == domain.DupSimilar {
		s := v.Similarity
		g.Similarity = &s
	}
	for _, m := range v.Members {
		j := dupMemberJSON{
			SpaceID: m.Space, SpaceName: m.SpaceName, ID: m.UUID, Name: m.Name, Path: "/" + m.Path, Size: m.Size,
			Mtime: m.Mtime.UTC().Format(time.RFC3339Nano), Favorite: m.Favorite, Albums: m.Albums, Suggested: m.Suggested,
		}
		if m.Suggested {
			r := m.Reason
			j.Reason = &r
			if c := dedup.ReasonCode(r); c != "" {
				j.ReasonCode = &c
			}
			g.SuggestedID = m.UUID
		}
		if mi := m.Media; mi != nil {
			j.Media = toMediaJSON(*mi)
			if w, h := mi.DisplaySize(); w > 0 && h > 0 {
				j.Width, j.Height = &w, &h
			}
			if mi.TakenAt != nil && mi.MetaDone {
				t := mi.TakenAt.UTC().Format(time.RFC3339)
				j.TakenAt = &t
			}
			if cam := strings.TrimSpace(mi.CameraMake + " " + mi.CameraModel); cam != "" {
				j.Camera = &cam
			}
			j.HasGPS = mi.GPSLat != nil
		}
		g.Members = append(g.Members, j)
	}
	return g
}

func (d Deps) listDuplicates(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	req := dedup.ListRequest{Kind: q.Get("kind"), Space: q.Get("space"), Type: q.Get("type"), Cursor: q.Get("cursor")}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			d.fail(w, r, fmt.Errorf("limit must be a positive integer: %w", domain.ErrInvalid))
			return
		}
		req.Limit = n
	}
	page, err := d.Duplicates.List(r.Context(), req)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := struct {
		Items      []dupGroupJSON `json:"items"`
		NextCursor *string        `json:"next_cursor"`
		Total      int            `json:"total"`
	}{Items: make([]dupGroupJSON, 0, len(page.Items)), Total: page.Total}
	for _, v := range page.Items {
		out.Items = append(out.Items, toDupGroupJSON(v))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) duplicatesSummary(w nethttp.ResponseWriter, r *nethttp.Request) {
	s := d.Duplicates.Summary()
	out := struct {
		Groups              int     `json:"groups"`
		ExactGroups         int     `json:"exact_groups"`
		SimilarGroups       int     `json:"similar_groups"`
		ReclaimableBytes    int64   `json:"reclaimable_bytes"`
		SimilarBytes        int64   `json:"similar_bytes"`
		PendingFingerprints int     `json:"pending_fingerprints"`
		Working             bool    `json:"working"`
		UpdatedAt           *string `json:"updated_at"`
	}{s.ExactGroups + s.SimilarGroups, s.ExactGroups, s.SimilarGroups, s.ReclaimableBytes, s.SimilarBytes, s.PendingFingerprints, s.Working, nil}
	if s.UpdatedAt != nil {
		v := s.UpdatedAt.UTC().Format(time.RFC3339)
		out.UpdatedAt = &v
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

type trashedJSON struct {
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
	TrashID   string `json:"trash_id"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
}

func toTrashedJSON(in []dedup.Trashed) []trashedJSON {
	out := make([]trashedJSON, 0, len(in))
	for _, t := range in {
		out = append(out, trashedJSON{SpaceID: t.SpaceID, SpaceName: t.SpaceName, TrashID: t.TrashID, Path: "/" + t.Path, Size: t.Size})
	}
	return out
}

type nodeRefJSON struct {
	SpaceID string `json:"space_id"`
	NodeID  string `json:"node_id"`
}

func (d Deps) keepDuplicate(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Keep []nodeRefJSON `json:"keep"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	keep := make([]domain.NodeRef, 0, len(body.Keep))
	for _, k := range body.Keep {
		keep = append(keep, domain.NodeRef{SpaceID: k.SpaceID, NodeUUID: k.NodeID})
	}
	res, err := d.Duplicates.Keep(r.Context(), r.PathValue("groupId"), keep)
	d.writeKeepResult(w, r, res, err)
}

// trashDuplicateGroup moves every copy of a group to the trash. It is a separate, explicit route so that an empty
// "keep" list of keepDuplicate can never trash a whole group by accident.
func (d Deps) trashDuplicateGroup(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Duplicates.TrashAll(r.Context(), r.PathValue("groupId"))
	d.writeKeepResult(w, r, res, err)
}

func (d Deps) writeKeepResult(w nethttp.ResponseWriter, r *nethttp.Request, res dedup.KeepResult, err error) {
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type failedJSON struct {
		SpaceID string `json:"space_id"`
		NodeID  string `json:"node_id"`
		Path    string `json:"path"`
		Error   string `json:"error"`
		Code    string `json:"code,omitempty"`
	}
	out := struct {
		Trashed    []trashedJSON `json:"trashed"`
		Failed     []failedJSON  `json:"failed"`
		FreedBytes int64         `json:"freed_bytes"`
	}{Trashed: toTrashedJSON(res.Trashed), Failed: make([]failedJSON, 0, len(res.Failed)), FreedBytes: res.FreedBytes}
	for _, f := range res.Failed {
		msg := f.Err.Error()
		if i := strings.Index(msg, "\n"); i >= 0 {
			msg = msg[:i]
		}
		out.Failed = append(out.Failed, failedJSON{SpaceID: f.SpaceID, NodeID: f.NodeID, Path: "/" + f.Path, Error: msg, Code: errorCode(f.Err)})
	}
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) dismissDuplicate(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Duplicates.Dismiss(r.Context(), r.PathValue("groupId")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// applySuggestions answers the preview (dry_run) at once; otherwise it starts a job that handles every matching
// group, however many, in the background.
func (d Deps) applySuggestions(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Type   string `json:"type"`
		Space  string `json:"space"`
		DryRun bool   `json:"dry_run"`
	}
	if !d.decode(w, r, &body, true) {
		return
	}
	if !body.DryRun {
		if d.Jobs == nil {
			d.fail(w, r, fmt.Errorf("background jobs are not available: %w", domain.ErrInvalid))
			return
		}
		d.startJob(w, r, jobs.KindDuplicatesApply, jobs.ApplyParams{Type: body.Type, Space: body.Space})
		return
	}
	res, err := d.Duplicates.ApplySuggestions(r.Context(), dedup.BatchRequest{Type: body.Type, Space: body.Space, DryRun: true})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, struct {
		Groups int   `json:"groups"`
		Files  int   `json:"files"`
		Bytes  int64 `json:"bytes"`
	}{res.Groups, res.Files, res.Bytes})
}

// flagNodes handles mask, unmask, archive and unarchive: {"items": [{"space_id", "node_id"}]}. forget is true for
// the actions that take a file out of the duplicate groups.
func (d Deps) flagNodes(forget bool, apply func(ctx context.Context, spaceID, nodeID string) error) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		var body struct {
			Items []nodeRefJSON `json:"items"`
		}
		if !d.decode(w, r, &body, false) {
			return
		}
		if len(body.Items) == 0 || len(body.Items) > 1000 {
			d.fail(w, r, fmt.Errorf("items must hold between 1 and 1000 files: %w", domain.ErrInvalid))
			return
		}
		var done []domain.NodeRef
		for _, it := range body.Items {
			if err := apply(r.Context(), it.SpaceID, it.NodeID); err != nil {
				if forget && len(done) > 0 {
					d.Duplicates.Forget(done)
				}
				d.fail(w, r, err)
				return
			}
			done = append(done, domain.NodeRef{SpaceID: it.SpaceID, NodeUUID: it.NodeID})
		}
		if forget {
			d.Duplicates.Forget(done)
		}
		writeJSON(w, nethttp.StatusOK, map[string]int{"updated": len(done)})
	}
}

func (d Deps) listHidden(w nethttp.ResponseWriter, r *nethttp.Request) {
	items, err := d.Duplicates.ListHidden(r.Context(), 1000)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type hiddenJSON struct {
		SpaceID   string     `json:"space_id"`
		SpaceName string     `json:"space_name"`
		ID        string     `json:"id"`
		Name      string     `json:"name"`
		Kind      string     `json:"kind"`
		Path      string     `json:"path"`
		Size      int64      `json:"size"`
		MaskedAt  string     `json:"masked_at"`
		Media     *mediaJSON `json:"media"`
	}
	out := struct {
		Items []hiddenJSON `json:"items"`
	}{Items: make([]hiddenJSON, 0, len(items))}
	for _, h := range items {
		j := hiddenJSON{SpaceID: h.SpaceID, SpaceName: h.SpaceName, ID: h.Node.UUID, Name: h.Node.Name, Kind: h.Node.Kind, Path: "/" + h.Path,
			Size: h.Node.Size, MaskedAt: h.MaskedAt.UTC().Format(time.RFC3339)}
		if h.Media != nil {
			j.Media = toMediaJSON(*h.Media)
		}
		out.Items = append(out.Items, j)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}
