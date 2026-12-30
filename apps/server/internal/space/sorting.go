package space

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/inbox"
)

// Sorting rules: the user says where some files of the receiving folder belong ("photos go to Photos/<year>/..."). The
// first enabled rule that applies to a file makes its suggestion, before the ones learnt from the moves and the names
// of the folders (see inbox.go). A rule never moves anything by itself: the user accepts, one entry or many
// (SortInbox), and the missing folders are created then.
//
// The rules are one JSON list in the settings of the instance, in order of priority.

const (
	sortingRulesKey = "sorting_rules"
	maxSortingRules = 100
	// MaxSortItems bounds the entries of one SortInbox.
	MaxSortItems = 5000
	// previewExamples is the number of files a preview shows.
	previewExamples = 5
	// ruleScore outranks every other suggestion.
	ruleScore = 1 << 30
	// moveWaitPoll is how often SortInbox looks at the move to another space it waits for.
	moveWaitPoll = 200 * time.Millisecond
)

// SortingRules returns the rules, in order of priority.
func (s *Service) SortingRules(ctx context.Context) ([]inbox.Rule, error) {
	store, err := s.receivingStore()
	if err != nil {
		return nil, nil // a service without settings has no rules
	}
	all, err := store.ListSettings(ctx)
	if err != nil {
		return nil, err
	}
	var rules []inbox.Rule
	if v, ok := all[sortingRulesKey]; ok {
		if err := json.Unmarshal([]byte(v), &rules); err != nil {
			s.cfg.Log.Warn("ignoring unreadable sorting rules", "err", err)
			return nil, nil
		}
	}
	return rules, nil
}

// SetSortingRules replaces the rules. A rule without an id gets one. An invalid rule (*inbox.RuleError) refuses the list.
func (s *Service) SetSortingRules(ctx context.Context, rules []inbox.Rule) ([]inbox.Rule, error) {
	store, err := s.receivingStore()
	if err != nil {
		return nil, err
	}
	if len(rules) > maxSortingRules {
		return nil, fmt.Errorf("at most %d rules: %w", maxSortingRules, domain.ErrInvalid)
	}
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return nil, err
	}
	cur, err := s.SortingRules(ctx)
	if err != nil {
		return nil, err
	}
	saved := make(map[inbox.Rule]bool, len(cur))
	for _, r := range cur {
		saved[r] = true
	}
	out := make([]inbox.Rule, 0, len(rules))
	seen := map[string]bool{}
	for _, r := range rules {
		r.Name = strings.TrimSpace(r.Name)
		if r.ID == "" || seen[r.ID] {
			if r.ID, err = newID(); err != nil {
				return nil, err
			}
		}
		seen[r.ID] = true
		// A rule already there may have become invalid (its space was removed): it must not block a change of the others.
		off := r
		off.Enabled = true
		if !saved[r] && !saved[off] {
			if r.Name == "" || len(r.Name) > 200 {
				return nil, &inbox.RuleError{Code: inbox.RuleErrName, Text: "a rule needs a name"}
			}
			if _, err := s.checkRule(ctx, cfg, r); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	if err := store.SetSetting(ctx, sortingRulesKey, string(b)); err != nil {
		return nil, err
	}
	s.cfg.Log.Info("sorting rules changed", "count", len(out))
	return out, nil
}

// checkRule compiles a rule and checks its destination.
func (s *Service) checkRule(ctx context.Context, cfg ReceivingConfig, r inbox.Rule) (*inbox.Compiled, error) {
	c, err := inbox.Compile(r)
	if err != nil {
		return nil, err
	}
	if _, err := s.cfg.Spaces.GetSpace(ctx, r.SpaceID); err != nil {
		if errors.Is(err, domain.ErrNotFound) || r.SpaceID == "" {
			return nil, &inbox.RuleError{Code: inbox.RuleErrSpace, Text: "the space of the rule does not exist"}
		}
		return nil, err
	}
	p, err := ruleFolder(c.Sample())
	if err != nil {
		return nil, inbox.NewTargetError(err.Error())
	}
	if _, in := within(cfg.Path, p); cfg.Enabled && r.SpaceID == cfg.SpaceID && in {
		return nil, &inbox.RuleError{Code: inbox.RuleErrInside, Text: "the target is inside the receiving folder"}
	}
	return c, nil
}

// ruleFolder checks that an expanded target is a folder path that can be created.
func ruleFolder(target string) (string, error) {
	p, err := NormalizePath(target)
	if err != nil || p == "" {
		return p, err
	}
	if reserved(p) {
		return "", fmt.Errorf("%q is reserved: %w", p, domain.ErrInvalid)
	}
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		segs[i] = NormalizeName(seg)
		if err := ValidateFilename(segs[i]); err != nil {
			return "", err
		}
	}
	return strings.Join(segs, "/"), nil
}

// sorter makes the suggestions of a listing: the rules first, then what the moves and the folders tell.
type sorter struct {
	s       *Service
	cfg     ReceivingConfig
	rules   []*inbox.Compiled
	targets []suggestTarget
}

func (s *Service) newSorter(ctx context.Context, cfg ReceivingConfig) (*sorter, error) {
	rules, err := s.SortingRules(ctx)
	if err != nil {
		return nil, err
	}
	so := &sorter{s: s, cfg: cfg, targets: s.suggestTargets(ctx, cfg)}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		c, err := inbox.Compile(r)
		if err != nil {
			s.cfg.Log.Warn("ignoring an invalid sorting rule", "rule", r.ID, "err", err)
			continue
		}
		so.rules = append(so.rules, c)
	}
	return so, nil
}

// suggest returns the destination proposed for an entry of the receiving folder, nil when nothing fits. media is its
// media row, when it has one.
func (so *sorter) suggest(ctx context.Context, n domain.Node, media *domain.MediaInfo) (*InboxSuggestion, error) {
	if n.Kind == domain.KindFile {
		for _, r := range so.rules {
			sug, err := so.fromRule(ctx, r, n.Name, takenAt(media))
			if sug != nil || err != nil {
				return sug, err
			}
		}
	}
	return so.s.bestSuggestion(ctx, so.targets, n.Name, n.UUID)
}

// takenAt is when the picture was taken according to its own metadata (not the date of the file, which is often that
// of a copy).
func takenAt(m *domain.MediaInfo) *time.Time {
	if m == nil || !m.MetaDone || m.TakenSource != domain.TakenExif {
		return nil
	}
	return m.TakenAt
}

func (so *sorter) fromRule(ctx context.Context, r *inbox.Compiled, name string, taken *time.Time) (*InboxSuggestion, error) {
	dest, ok := r.Destination(name, taken)
	if !ok {
		return nil, nil
	}
	p, err := ruleFolder(dest)
	if err != nil {
		return nil, nil // a captured value that cannot be a folder name
	}
	if _, in := within(so.cfg.Path, p); in && r.SpaceID == so.cfg.SpaceID {
		return nil, nil
	}
	for _, t := range so.targets {
		if t.sp.ID != r.SpaceID {
			continue
		}
		p, uuid, err := t.g.existing(ctx, p)
		if err != nil {
			return nil, err
		}
		return &InboxSuggestion{
			SpaceID: t.sp.ID, SpaceName: t.sp.Name, NewFolder: uuid == "" && p != "",
			Suggestion: inbox.Suggestion{
				ParentUUID: uuid, Path: p, Score: ruleScore, Reason: fmt.Sprintf("Rule “%s”", r.Name),
				ReasonCode: inbox.ReasonCodeRule, ReasonParams: map[string]any{"rule": r.Name},
			},
		}, nil
	}
	return nil, nil // the space is offline, read-only or gone
}

// existing writes p with the case of the folders that are already there ("photos/2026" when only "Photos" exists would
// be a second folder that Windows cannot tell apart), and returns the uuid of the folder when it exists.
func (g *suggester) existing(ctx context.Context, p string) (string, string, error) {
	if err := g.load(ctx); err != nil {
		return "", "", err
	}
	if p == "" {
		return "", "", nil
	}
	out, uuid := "", ""
	for _, seg := range strings.Split(p, "/") {
		next := path.Join(out, seg)
		uuid = ""
		if f, ok := g.exact[next]; ok {
			uuid = f.UUID
		} else if f, ok := g.folded[foldName(next)]; ok {
			next, uuid = f.Path, f.UUID
		}
		out = next
	}
	return out, uuid, nil
}

// RulePreview is what a rule would do to the entries waiting now.
type RulePreview struct {
	// Problem is why the rule cannot be used, nil when it can.
	Problem *inbox.RuleError
	// Matches of the Total files waiting would be sent by the rule; Examples are the first of them.
	Matches  int
	Total    int
	Examples []RuleExample
	// Sample is the destination of the sample name, "" when the rule does not apply to it.
	Sample string
}

// RuleExample is a file with the folder the rule sends it to.
type RuleExample struct {
	Name string
	Path string
}

// PreviewRule tries a rule, saved or not, on the loose files of the receiving folder, as if it were the only one, and on
// a file name to try ("" for none).
func (s *Service) PreviewRule(ctx context.Context, r inbox.Rule, sample string) (RulePreview, error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return RulePreview{}, err
	}
	res := RulePreview{Examples: []RuleExample{}}
	c, err := s.checkRule(ctx, cfg, r)
	if err != nil {
		if errors.As(err, &res.Problem) {
			return res, nil
		}
		return res, err
	}
	folder := func(name string, taken *time.Time) (string, bool) {
		dest, ok := c.Destination(name, taken)
		if !ok {
			return "", false
		}
		p, err := ruleFolder(dest)
		return path.Join("/", p), err == nil
	}
	if sample != "" {
		if p, ok := folder(sample, nil); ok {
			res.Sample = p
		}
	}
	entries, _, err := s.waiting(ctx, cfg, "")
	if err != nil {
		return res, err
	}
	for _, e := range entries {
		if e.Node.Kind != domain.KindFile {
			continue
		}
		res.Total++
		p, ok := folder(e.Node.Name, takenAt(e.Media))
		if !ok {
			continue
		}
		res.Matches++
		if len(res.Examples) < previewExamples {
			res.Examples = append(res.Examples, RuleExample{Name: e.Node.Name, Path: p})
		}
	}
	return res, nil
}

// SortProgress follows a SortInbox.
type SortProgress struct {
	Done   func(n int)
	Failed func(spaceID string, err error)
}

// SortInbox accepts the suggestions of many entries of the receiving folder. What goes to another space is grouped by
// destination folder: one move per folder, waited for, so that canceling ctx stops the rest. An entry that has no
// suggestion any more is a failure; nothing is ever overwritten.
func (s *Service) SortInbox(ctx context.Context, nodeIDs []string, pr SortProgress) error {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return domain.ErrReceivingDisabled
	}
	so, err := s.newSorter(ctx, cfg)
	if err != nil {
		return err
	}
	type folder struct{ space, path string }
	var order []folder
	groups := map[folder][]string{}
	for _, id := range nodeIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		e, err := s.undecided(ctx, cfg.SpaceID, id)
		var sug *InboxSuggestion
		if err == nil {
			sug, err = so.suggest(ctx, e.node, mediaOf(ctx, e.ns, e.node))
		}
		if err == nil && sug == nil {
			err = fmt.Errorf("no suggestion for %q: %w", e.node.Name, domain.ErrInvalid)
		}
		if err == nil && sug.SpaceID != cfg.SpaceID {
			f := folder{sug.SpaceID, sug.Path}
			if groups[f] == nil {
				order = append(order, f)
			}
			groups[f] = append(groups[f], e.path)
			continue
		}
		if err == nil {
			_, err = s.acceptSuggestion(ctx, e, sug)
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			pr.Failed(cfg.SpaceID, err)
			continue
		}
		pr.Done(1)
	}
	for _, f := range order {
		paths := groups[f]
		moved, err := s.moveAndWait(ctx, cfg.SpaceID, CrossMoveRequest{
			Paths: paths, DestSpaceID: f.space, DestPath: f.path, Origin: domain.MoveOriginInbox, Quiet: true,
		})
		pr.Done(moved)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if moved < len(paths) && err == nil {
			err = fmt.Errorf("the file could not be moved: %w", domain.ErrConflict)
		}
		for range len(paths) - moved {
			pr.Failed(f.space, err)
		}
	}
	return nil
}

// moveAndWait runs a move to another space to its end and returns how many of its entries left the source.
func (s *Service) moveAndWait(ctx context.Context, srcID string, req CrossMoveRequest) (int, error) {
	if err := s.ensureFolder(ctx, req.DestSpaceID, req.DestPath); err != nil {
		return 0, err
	}
	job, err := s.StartMove(ctx, srcID, req)
	if err != nil {
		return 0, err
	}
	t := time.NewTicker(moveWaitPoll)
	defer t.Stop()
	for job.Active() {
		select {
		case <-ctx.Done():
			if _, err := s.CancelMove(context.WithoutCancel(ctx), job.ID); err != nil && !errors.Is(err, domain.ErrConflict) {
				s.cfg.Log.Warn("cannot cancel a move", "job", job.ID, "err", err)
			}
			return 0, ctx.Err()
		case <-t.C:
		}
		if job, err = s.GetMoveJob(ctx, job.ID); err != nil {
			return 0, err
		}
	}
	_, drv, _, err := s.open(ctx, srcID)
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, p := range req.Paths {
		if _, err := drv.Stat(ctx, p); err != nil {
			moved++
		}
	}
	if job.State == domain.MoveFailed {
		return moved, errors.New(job.Error)
	}
	return moved, nil
}

func mediaOf(ctx context.Context, ns domain.NodeStore, n domain.Node) *domain.MediaInfo {
	if n.Kind != domain.KindFile {
		return nil
	}
	m, err := ns.GetMedia(ctx, n.UUID)
	if err != nil {
		return nil // not a picture, or not looked at yet
	}
	return &m
}
