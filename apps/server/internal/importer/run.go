package importer

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"lukechampine.com/blake3"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
)

const (
	// maxConsecutiveErrors ends a job whose entries keep failing: the destination is probably gone.
	maxConsecutiveErrors = 50
	// maxSeen bounds the memory of the job-local index of what was already imported.
	maxSeen = 300_000
	// duplicateCandidates is how many files of the same size are compared with an incoming one.
	duplicateCandidates = 64
	albumBatch          = 200
)

var copyBufs = sync.Pool{New: func() any { b := make([]byte, 256<<10); return &b }}

// copyCtx copies src to dst, stopping when ctx ends.
func copyCtx(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	bp := copyBufs.Get().(*[]byte)
	defer copyBufs.Put(bp)
	buf := *bp
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return total, werr
			}
			total += int64(n)
		}
		if rerr == io.EOF {
			return total, nil
		}
		if rerr != nil {
			return total, rerr
		}
	}
}

// tally counts the outcomes of a job.
type tally struct {
	imported, duplicates int
	impBytes, dupBytes   int64
	errors               int
	errList              []ReportError
	albums               map[string]*AlbumReport
	// bySpace is what a simulation would write, per space.
	bySpace map[string]int64
	// tree previews the folders of a simulation, aggregated per folder (bounded by maxTreeNodes).
	tree          map[treeKey]*TreeNode
	treeTruncated bool
}

func newTally() *tally {
	return &tally{albums: map[string]*AlbumReport{}, bySpace: map[string]int64{}, tree: map[treeKey]*TreeNode{}}
}

type treeKey struct{ space, path string }

// addTree counts a file in the folder preview. base is the destination folder, folder the final folder of the
// file (inside base): the levels below base.maxTreeDepth are folded into their ancestor.
func (t *tally) addTree(space, base, folder string, size int64, dup bool) {
	if folder != base && base != "" && !strings.HasPrefix(folder, base+"/") {
		return
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(folder, base), "/")
	if rest != "" {
		if parts := strings.Split(rest, "/"); len(parts) > maxTreeDepth {
			folder = joinPath(base, strings.Join(parts[:maxTreeDepth], "/"))
		}
	}
	k := treeKey{space, folder}
	n := t.tree[k]
	if n == nil {
		if len(t.tree) >= maxTreeNodes {
			t.treeTruncated = true
			// Fold the file into the closest folder that is already listed, if any.
			for p := folder; p != ""; {
				i := strings.LastIndexByte(p, '/')
				if i < 0 {
					p = ""
				} else {
					p = p[:i]
				}
				if a := t.tree[treeKey{space, p}]; a != nil {
					n = a
					break
				}
			}
			// (the loop ends after trying the root of the space, p == "")
			if n == nil {
				return
			}
		} else {
			n = &TreeNode{Space: space, Path: folder}
			t.tree[k] = n
		}
	}
	if dup {
		n.Duplicates++
	} else {
		n.Files++
		n.Bytes += size
	}
}

// treeNodes lists the preview sorted by space and path.
func (t *tally) treeNodes() []TreeNode {
	out := make([]TreeNode, 0, len(t.tree))
	for _, n := range t.tree {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Space != out[j].Space {
			return out[i].Space < out[j].Space
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func (t *tally) album(name string) *AlbumReport {
	a := t.albums[name]
	if a == nil {
		a = &AlbumReport{Name: name}
		t.albums[name] = a
	}
	return a
}

func (t *tally) addError(archive, p, reason string) {
	t.errors++
	if len(t.errList) < maxReportErrors {
		t.errList = append(t.errList, ReportError{Archive: archive, Path: p, Reason: reason})
	}
}

type scanResult struct {
	photosFiles, driveFiles int
	photosBytes, driveBytes int64
	unsupported             map[string]int
	metadata                int
}

type seenKey struct {
	space string
	size  int64
	hash  [16]byte
}

// run is the state of one execution of a job.
type run struct {
	s       *Service
	act     *activity
	job     domain.ImportJob
	req     Request
	resumed bool
	dry     bool
	src     ArchiveSource

	archives  []LocalArchive
	takeout   map[string]bool // archives (by name) that are a Google Takeout: the others are plain files and folders
	bad       map[string]bool // archives that could not be read to the end
	extra     []ReportError   // refusals that are not an entry of the job: unsafe paths, unreadable archives
	tally     *tally
	index     *sidecarIndex
	scan      scanResult
	warnings  []string
	warnCodes []Coded // parallel to warnings
	failure   *Coded  // translatable form of the error that failed the job, when it has one

	seen     map[seenKey]domain.NodeRef
	hashes   map[string]string
	dirs     map[string]bool
	consec   int
	workDir  string
	albumNew int
	deleted  []string
}

func (r *run) prog(f func(p *Progress)) { r.s.report(r.act, f) }

// warn records a note of the report (once, at most 20): msg is the English text, code and params its translatable form.
func (r *run) warn(code string, params map[string]any, msg string) {
	for _, w := range r.warnings {
		if w == msg {
			return
		}
	}
	if len(r.warnings) < 20 {
		r.warnings = append(r.warnings, msg)
		r.warnCodes = append(r.warnCodes, Coded{Code: code, Params: params})
	}
}

func (s *Service) runJob(ctx context.Context, a *activity, j domain.ImportJob, req Request, resumed bool) {
	r := &run{
		s: s, act: a, job: j, req: req, resumed: resumed, dry: j.DryRun, tally: newTally(), index: newSidecarIndex(),
		takeout: map[string]bool{}, bad: map[string]bool{}, seen: map[seenKey]domain.NodeRef{}, hashes: map[string]string{}, dirs: map[string]bool{},
		workDir: filepath.Join(s.cfg.StateDir, "tmp", "import", j.ID),
	}
	switch req.Source.Kind {
	case domain.ImportModeFolder:
		r.src = folderSource{roots: s.rootDir}
	case domain.ImportModeURL:
		r.src = urlSource{dl: s.dl}
	case domain.ImportModeUpload:
		r.src = uploadSource{s: s, job: j.ID}
	}
	err := r.execute(ctx)
	_ = os.RemoveAll(r.workDir)

	s.mu.Lock()
	canceled := a.canceled
	s.mu.Unlock()
	end := context.WithoutCancel(ctx)
	switch {
	case err == nil:
		j.Status = domain.ImportDone
	case s.base.Err() != nil && !canceled:
		j.Status = domain.ImportInterrupted
	case canceled:
		j.Status = domain.ImportCanceled
	default:
		j.Status, j.Error = domain.ImportFailed, err.Error()
		r.failure = failureOf(err)
	}
	if us, ok := r.src.(uploadSource); ok {
		// The extracted files go whatever happened. The uploaded archives go too, except after a simulation (the real
		// import needs them) and after a stop that can be resumed.
		us.cleanup(req.Source, r.dry || j.Status == domain.ImportInterrupted)
	}
	if j.Status == domain.ImportDone && !r.dry {
		r.deleteArchives(end)
	}
	if j.Status != domain.ImportInterrupted {
		j.FinishedAt = s.cfg.Now().UTC()
		rep := r.buildReport(end, j)
		if b, merr := json.Marshal(rep); merr == nil {
			j.Report = string(b)
		}
	}
	if uerr := s.cfg.Store.UpdateImportJob(end, j); uerr != nil {
		s.cfg.Log.Error("cannot store the import job", "job", j.ID, "err", uerr)
	}
	if j.Status == domain.ImportDone {
		if !r.dry {
			r.src.Release(r.archives)
			if derr := s.cfg.Store.DeleteImportEntries(end, j.ID); derr != nil {
				s.cfg.Log.Warn("cannot forget the entries of the import", "job", j.ID, "err", derr)
			}
		}
	}
	if j.Status == domain.ImportDone || j.Status == domain.ImportFailed {
		res := domain.ResultOK
		if j.Status == domain.ImportFailed {
			res = domain.ResultError
		}
		s.cfg.Audit.Record(end, audit.Event{
			Actor: domain.ActorSystem, Action: "import.finish", Result: res,
			Details: map[string]any{
				"job": j.ID, "mode": j.Mode, "dry_run": j.DryRun, "outcome": j.Status, "imported": r.tally.imported,
				"duplicates": r.tally.duplicates, "errors": r.tally.errors + len(r.extra), "bytes": r.tally.impBytes,
				"seconds": int64(j.FinishedAt.Sub(j.StartedAt).Seconds()), "error": j.Error,
			},
		})
	}
	s.notifyFinished(end, j, r)
	if perr := s.cfg.Store.PurgeImportJobs(end, keepJobs); perr != nil {
		s.cfg.Log.Warn("cannot trim the import history", "err", perr)
	}
	level := slog.LevelInfo
	if j.Status == domain.ImportFailed {
		level = slog.LevelError
	}
	s.cfg.Log.Log(end, level, "import finished", "job", j.ID, "status", j.Status, "dry_run", j.DryRun, "imported", r.tally.imported,
		"duplicates", r.tally.duplicates, "errors", r.tally.errors, "error", j.Error)
}

func (r *run) execute(ctx context.Context) error {
	if err := os.MkdirAll(r.workDir, 0o700); err != nil {
		return fmt.Errorf("create the work folder: %w", err)
	}
	r.prog(func(p *Progress) { p.Phase = "Preparing" })
	archives, err := r.src.Acquire(ctx, r.req.Source, func(item string, done, total int64) {
		phase := "Downloading"
		if r.req.Source.Kind == domain.ImportModeUpload {
			phase = "Extracting"
		}
		r.prog(func(p *Progress) { p.Phase, p.Item, p.Bytes, p.Total = phase, item, done, 0 })
	})
	if err != nil {
		return err
	}
	r.archives = archives
	if r.resumed {
		if err := r.loadTally(ctx); err != nil {
			return err
		}
	}

	// Pass 1: what the archives hold, and their sidecars.
	r.scan.unsupported = map[string]int{}
	r.prog(func(p *Progress) { p.Phase, p.Bytes, p.Done, p.Total = "Reading the archives", 0, 0, 0 })
	for _, la := range archives {
		if err := r.scanArchive(ctx, la); err != nil {
			return err
		}
	}
	total := r.scan.photosFiles + r.scan.driveFiles
	if !r.dry && !r.resumed {
		if err := r.checkSpace(ctx); err != nil {
			return err
		}
	}

	// Pass 2: the files.
	phase := "Importing"
	if r.dry {
		phase = "Simulating"
	}
	r.prog(func(p *Progress) { p.Phase, p.Item, p.Bytes, p.Done, p.Total = phase, "", 0, 0, total })
	for _, la := range archives {
		if r.bad[la.Name] {
			continue
		}
		if err := r.importArchive(ctx, la); err != nil {
			return err
		}
	}
	if !r.dry && r.req.Rules.Albums {
		r.prog(func(p *Progress) { p.Phase, p.Item = "Creating albums", "" })
		r.finishAlbums(ctx)
	}
	return nil
}

// ---- pass 1 -----------------------------------------------------------------------------------

const (
	actSkip = iota
	actImport
	actMeta
)

func isJSON(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".json") }

// route decides what to do with an entry; reason says why an entry is skipped. Only the entries of a Takeout get the
// Google treatment (products, albums, sidecars); everything else keeps its folders under the destination.
func (r *run) route(takeout bool, prefix string, e Entry) (act int, c classified, reason string) {
	rules := r.req.Rules
	if !takeout {
		c = classifyPlain(path.Join(prefix, e.Path))
		switch {
		case isJunk(e.Path):
			return actSkip, c, reasonSystemFiles
		case rules.DriveSpace == "":
			return actSkip, c, reasonNoDestination
		}
		return actImport, c, ""
	}
	c = classify(e.Path)
	switch c.Product {
	case "":
		return actSkip, c, reasonIndexPages
	case productPhotos:
		if rules.PhotosSpace == "" {
			return actSkip, c, reasonPhotosOff
		}
		if isJSON(c.Name) {
			return actMeta, c, ""
		}
		if c.Trashed {
			return actSkip, c, reasonPhotosTrash
		}
		return actImport, c, ""
	case productDrive:
		if rules.DriveSpace == "" {
			return actSkip, c, reasonDriveOff
		}
		return actImport, c, ""
	}
	return actSkip, c, c.Product + reasonNotImported
}

func (r *run) scanArchive(ctx context.Context, la LocalArchive) error {
	ar, err := openLocal(la, r.s.cfg.Limits)
	if err != nil {
		return r.refuseArchive(la, err)
	}
	defer ar.Close()
	r.prog(func(p *Progress) { p.Item = la.Name })
	tk := la.File == "" && detectTakeout(ctx, ar)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.takeout[la.Name] = tk
	err = ar.Walk(ctx, func(e Entry, rd io.Reader) error {
		act, c, reason := r.route(tk, plainPrefix(la), e)
		switch act {
		case actSkip:
			r.scan.unsupported[reason]++
		case actMeta:
			r.scan.metadata++
			if e.Size > maxSidecarBytes {
				return nil
			}
			data, rerr := io.ReadAll(rd)
			if rerr != nil {
				return rerr
			}
			if title, m, perr := parseSidecar(bytes.NewReader(data), r.s.cfg.Now()); perr == nil {
				r.index.add(path.Dir(e.Path), c.Name, title, m)
			}
		case actImport:
			if c.Product == productPhotos {
				r.scan.photosFiles++
				r.scan.photosBytes += e.Size
			} else {
				r.scan.driveFiles++
				r.scan.driveBytes += e.Size
			}
		}
		return nil
	}, func(sk Skipped) {
		switch sk.Kind {
		case SkipUnsafe:
			r.extra = append(r.extra, ReportError{Archive: la.Name, Path: sk.Path, Reason: sk.Reason})
		case SkipLink, SkipSpecial:
			r.scan.unsupported[reasonLinks]++
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return r.refuseArchive(la, err)
	}
	return nil
}

// refuseArchive records an archive that cannot be read (corrupt, a bomb, not an archive): the others go on.
func (r *run) refuseArchive(la LocalArchive, err error) error {
	r.bad[la.Name] = true
	r.extra = append(r.extra, ReportError{
		Archive: la.Name, Reason: "the archive was not read: " + err.Error(),
		ReasonCode: CodeArchiveNotRead, ReasonParams: map[string]any{"error": err.Error()},
	})
	return nil
}

// checkSpace fails when a destination does not have room for what the archives hold.
func (r *run) checkSpace(ctx context.Context) error {
	need := map[string]int64{}
	if r.req.Rules.PhotosSpace != "" {
		need[r.req.Rules.PhotosSpace] += r.scan.photosBytes
	}
	if r.req.Rules.DriveSpace != "" {
		need[r.req.Rules.DriveSpace] += r.scan.driveBytes
	}
	for id, n := range need {
		free, err := r.s.cfg.Spaces.FreeBytes(ctx, id)
		if err == nil && free >= 0 && n > free {
			name, _ := r.s.cfg.Spaces.Check(ctx, id, false)
			return withCode(
				fmt.Errorf("not enough room in %q: %d bytes are needed and %d are free (simulate to see how much is new): %w", name, n, free, domain.ErrConflict),
				CodeNotEnoughRoom, map[string]any{"space": name, "needed": n, "free": free})
		}
	}
	return nil
}

// ---- pass 2 -----------------------------------------------------------------------------------

func (r *run) importArchive(ctx context.Context, la LocalArchive) error {
	ar, err := openLocal(la, r.s.cfg.Limits)
	if err != nil {
		return r.refuseArchive(la, err)
	}
	defer ar.Close()
	r.prog(func(p *Progress) { p.Item = la.Name })
	err = ar.Walk(ctx, func(e Entry, rd io.Reader) error {
		act, c, _ := r.route(r.takeout[la.Name], plainPrefix(la), e)
		if act != actImport {
			return nil
		}
		r.prog(func(p *Progress) { p.Done++; p.Item = e.Path })
		if !r.dry {
			if has, herr := r.s.cfg.Store.HasImportEntry(ctx, r.job.ID, la.Name, e.Path); herr != nil {
				return &jobError{herr}
			} else if has {
				r.prog(func(p *Progress) { p.Bytes += e.Size })
				return nil
			}
		}
		if err := r.importEntry(ctx, la, e, c, rd); err != nil {
			return &jobError{err}
		}
		r.prog(func(p *Progress) { p.Bytes += e.Size })
		return nil
	}, nil)
	if err != nil {
		var je *jobError
		switch {
		case errors.As(err, &je):
			return je.err // the job cannot go on: cancelled, destination gone, database error
		case ctx.Err() != nil:
			return ctx.Err()
		}
		// The archive itself stopped being readable: the others go on.
		r.bad[la.Name] = true
		r.extra = append(r.extra, ReportError{
			Archive: la.Name, Reason: "the archive stopped being readable: " + err.Error(),
			ReasonCode: CodeArchiveStopped, ReasonParams: map[string]any{"error": err.Error()},
		})
	}
	return nil
}

// jobError wraps an error that ends the job, to tell it from an error of the archive being read.
type jobError struct{ err error }

func (e *jobError) Error() string { return e.err.Error() }
func (e *jobError) Unwrap() error { return e.err }

// isFatal says that an error means every following entry would fail too.
func isFatal(err error) bool {
	return errors.Is(err, domain.ErrReadOnly) || errors.Is(err, domain.ErrOffline) || errors.Is(err, domain.ErrSuspended) ||
		errors.Is(err, syscall.ENOSPC)
}

func (r *run) spaceOf(c classified) string {
	if c.Product == productPhotos {
		return r.req.Rules.PhotosSpace
	}
	return r.req.Rules.DriveSpace
}

// treeAdd feeds the folder preview of a simulation (a real import does not build one: a resumed job would miss
// the entries it already handled).
func (r *run) treeAdd(spaceID string, c classified, taken time.Time, size int64, dup bool) {
	if !r.dry {
		return
	}
	folder, _ := r.req.Rules.destination(c, taken)
	base := sanitizePath(r.req.Rules.DriveFolder)
	if c.Product == productPhotos {
		base = sanitizePath(r.req.Rules.PhotosFolder)
	}
	r.tally.addTree(spaceID, base, folder, size, dup)
}

func (r *run) importEntry(ctx context.Context, la LocalArchive, e Entry, c classified, rd io.Reader) error {
	spaceID := r.spaceOf(c)
	var meta *sidecarMeta
	if c.Product == productPhotos {
		meta = r.index.find(path.Dir(e.Path), c.Name)
	}
	taken := e.ModTime
	if meta != nil && !meta.Taken.IsZero() {
		taken = meta.Taken
	}
	album := ""
	if r.req.Rules.Albums && c.Album != "" {
		if _, _, ok := domain.MediaTypeOf(c.Name); ok {
			album = strings.TrimSpace(c.Album)
		}
	}

	tmp, hash, err := r.stage(ctx, rd, e)
	if err != nil {
		if ctx.Err() != nil || isFatal(err) {
			return err
		}
		return r.fail(ctx, la, e, album, err)
	}
	defer func() {
		if tmp != "" { // not consumed by the space
			_ = os.Remove(tmp)
		}
	}()

	if ref, dup, err := r.findDuplicate(ctx, spaceID, e.Size, hash); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return r.fail(ctx, la, e, album, err)
	} else if dup {
		r.treeAdd(spaceID, c, taken, e.Size, true)
		r.consec = 0
		return r.record(ctx, domain.ImportEntry{
			JobID: r.job.ID, Archive: la.Name, Path: e.Path, Size: e.Size, Outcome: domain.ImportOutcomeDuplicate, Album: album,
			SpaceID: ref.SpaceID, NodeUUID: ref.NodeUUID,
		})
	}

	if r.dry {
		r.remember(spaceID, e.Size, hash, domain.NodeRef{SpaceID: spaceID})
		r.tally.bySpace[spaceID] += e.Size
		r.treeAdd(spaceID, c, taken, e.Size, false)
		r.consec = 0
		return r.record(ctx, domain.ImportEntry{
			JobID: r.job.ID, Archive: la.Name, Path: e.Path, Size: e.Size, Outcome: domain.ImportOutcomeImported, Album: album, SpaceID: spaceID,
		})
	}

	folder, name := r.req.Rules.destination(c, taken)
	if folder != "" {
		key := spaceID + "/" + folder
		if !r.dirs[key] {
			if err := r.s.cfg.Spaces.EnsureDir(ctx, spaceID, folder); err != nil {
				if ctx.Err() != nil || isFatal(err) {
					return err
				}
				return r.fail(ctx, la, e, album, fmt.Errorf("create folder %q: %w", folder, err))
			}
			if len(r.dirs) > 50_000 {
				r.dirs = map[string]bool{}
			}
			r.dirs[key] = true
		}
	}
	st, err := r.s.cfg.Spaces.Ingest(ctx, spaceID, folder, name, tmp, e.ModTimeOr(taken))
	if err != nil {
		if ctx.Err() != nil || isFatal(err) {
			return err
		}
		return r.fail(ctx, la, e, album, err)
	}
	tmp = "" // consumed
	if meta != nil && !meta.empty() {
		sc := domain.Sidecar{NodeUUID: st.NodeUUID, Description: meta.Desc, Source: "takeout"}
		if !meta.Taken.IsZero() {
			t := meta.Taken
			sc.TakenAt = &t
		}
		if meta.HasGeo {
			lat, lon := meta.Lat, meta.Lon
			sc.GPSLat, sc.GPSLon = &lat, &lon
		}
		if st.NodeUUID == "" {
			r.warn("metadata.indexLater", nil, "some files could not be indexed right away: their metadata was not stored (a scan will index them)")
		} else if err := r.s.cfg.Spaces.SetSidecar(ctx, spaceID, sc); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.warn("metadata.notStored", map[string]any{"error": err.Error()}, "the metadata of some files could not be stored: "+err.Error())
		}
	}
	r.remember(spaceID, e.Size, hash, domain.NodeRef{SpaceID: spaceID, NodeUUID: st.NodeUUID})
	r.consec = 0
	return r.record(ctx, domain.ImportEntry{
		JobID: r.job.ID, Archive: la.Name, Path: e.Path, Size: e.Size, Outcome: domain.ImportOutcomeImported, Album: album,
		SpaceID: spaceID, NodeUUID: st.NodeUUID, Dest: st.Path,
	})
}

// ModTimeOr is the modification time given to the stored file: the capture time for a photo, the date of the
// entry otherwise.
func (e Entry) ModTimeOr(taken time.Time) time.Time {
	if !taken.IsZero() && taken.Year() >= 1980 {
		return taken
	}
	if !e.ModTime.IsZero() && e.ModTime.Year() >= 1980 {
		return e.ModTime
	}
	return time.Time{}
}

// stage copies an entry to a temporary file (nothing for a simulation) while hashing it.
func (r *run) stage(ctx context.Context, rd io.Reader, e Entry) (tmp, hash string, err error) {
	h := blake3.New(32, nil)
	var f *os.File
	var w io.Writer = h
	if !r.dry {
		f, err = os.CreateTemp(r.workDir, "f-*")
		if err != nil {
			return "", "", fmt.Errorf("create a temporary file: %w", err)
		}
		w = io.MultiWriter(f, h)
	}
	n, err := copyCtx(ctx, w, rd)
	if f != nil {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		tmp = f.Name()
	}
	if err == nil && n != e.Size {
		err = fmt.Errorf("the entry has %d bytes, %d were announced", n, e.Size)
	}
	if err != nil {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
		return "", "", err
	}
	return tmp, hex.EncodeToString(h.Sum(nil)), nil
}

func keyOf(space string, size int64, hash string) seenKey {
	k := seenKey{space: space, size: size}
	b, _ := hex.DecodeString(hash)
	copy(k.hash[:], b)
	return k
}

func (r *run) remember(space string, size int64, hash string, ref domain.NodeRef) {
	if len(r.seen) >= maxSeen {
		r.warn("import.veryLarge", nil, "a very large import: duplicates between files of this import are only detected for the first files")
		return
	}
	r.seen[keyOf(space, size, hash)] = ref
}

// findDuplicate looks for a file with the same content in the space: among the files this job already handled,
// then among the files of the space that have the same size.
func (r *run) findDuplicate(ctx context.Context, spaceID string, size int64, hash string) (domain.NodeRef, bool, error) {
	if size == 0 {
		return domain.NodeRef{}, false, nil // empty files are not worth deduplicating
	}
	if ref, ok := r.seen[keyOf(spaceID, size, hash)]; ok {
		return ref, true, nil
	}
	cands, err := r.s.cfg.Spaces.FilesOfSize(ctx, spaceID, size)
	if err != nil {
		return domain.NodeRef{}, false, fmt.Errorf("look for duplicates: %w", err)
	}
	if len(cands) > duplicateCandidates {
		cands = cands[:duplicateCandidates]
	}
	for _, c := range cands {
		ck := spaceID + "/" + c.NodeUUID
		h, ok := r.hashes[ck]
		if !ok {
			if h, err = r.s.cfg.Spaces.HashFile(ctx, spaceID, c.Path, size); err != nil {
				if ctx.Err() != nil {
					return domain.NodeRef{}, false, ctx.Err()
				}
				continue // gone or changed meanwhile
			}
			if len(r.hashes) > 100_000 {
				r.hashes = map[string]string{}
			}
			r.hashes[ck] = h
		}
		if h == hash {
			return domain.NodeRef{SpaceID: spaceID, NodeUUID: c.NodeUUID}, true, nil
		}
	}
	return domain.NodeRef{}, false, nil
}

// record stores the outcome of an entry (not for a simulation) and counts it.
func (r *run) record(ctx context.Context, e domain.ImportEntry) error {
	if !r.dry {
		if err := r.s.cfg.Store.AddImportEntry(context.WithoutCancel(ctx), e); err != nil {
			return err
		}
	}
	r.count(e)
	return nil
}

func (r *run) count(e domain.ImportEntry) {
	t := r.tally
	switch e.Outcome {
	case domain.ImportOutcomeImported:
		t.imported++
		t.impBytes += e.Size
		if e.Album != "" {
			t.album(e.Album).Imported++
		}
	case domain.ImportOutcomeDuplicate:
		t.duplicates++
		t.dupBytes += e.Size
		if e.Album != "" {
			t.album(e.Album).Duplicates++
		}
	case domain.ImportOutcomeError:
		t.addError(e.Archive, e.Path, e.Error)
	}
}

// fail records an entry that could not be imported and goes on, unless they keep failing.
func (r *run) fail(ctx context.Context, la LocalArchive, e Entry, _ string, err error) error {
	r.s.cfg.Log.Warn("import: entry failed", "job", r.job.ID, "archive", la.Name, "path", e.Path, "err", err)
	if rerr := r.record(ctx, domain.ImportEntry{
		JobID: r.job.ID, Archive: la.Name, Path: e.Path, Size: e.Size, Outcome: domain.ImportOutcomeError, Album: "", Error: shorten(err.Error(), 300),
	}); rerr != nil {
		return rerr
	}
	r.consec++
	if r.consec >= maxConsecutiveErrors {
		return errTooManyErrors
	}
	return nil
}

// loadTally restores the counts of a resumed job from what it recorded.
func (r *run) loadTally(ctx context.Context) error {
	totals, err := r.s.cfg.Store.ImportTotals(ctx, r.job.ID)
	if err != nil {
		return err
	}
	for _, t := range totals {
		switch t.Outcome {
		case domain.ImportOutcomeImported:
			r.tally.imported += t.Count
			r.tally.impBytes += t.Bytes
			if t.Album != "" {
				r.tally.album(t.Album).Imported += t.Count
			}
		case domain.ImportOutcomeDuplicate:
			r.tally.duplicates += t.Count
			r.tally.dupBytes += t.Bytes
			if t.Album != "" {
				r.tally.album(t.Album).Duplicates += t.Count
			}
		}
		// The entries that failed are not counted: a resumed job tries them again.
	}
	return nil
}

// ---- albums -----------------------------------------------------------------------------------

func (r *run) finishAlbums(ctx context.Context) {
	cur, curID := "", ""
	var batch []domain.NodeRef
	flush := func() {
		if curID == "" || len(batch) == 0 {
			batch = batch[:0]
			return
		}
		if _, err := r.s.cfg.Albums.Add(ctx, curID, batch); err != nil && ctx.Err() == nil {
			failed := 0
			for _, ref := range batch {
				if _, err := r.s.cfg.Albums.Add(ctx, curID, []domain.NodeRef{ref}); err != nil {
					failed++
				}
			}
			if failed > 0 {
				r.warn("album.notFilled", map[string]any{"count": failed, "album": cur}, fmt.Sprintf("%d files could not be added to the album %q", failed, cur))
			}
		}
		batch = batch[:0]
	}
	err := r.s.cfg.Store.ForEachImportAlbumItem(ctx, r.job.ID, func(it domain.ImportAlbumItem) error {
		if it.Album != cur {
			flush()
			cur, curID = it.Album, r.albumID(ctx, it.Album)
		}
		if curID != "" {
			batch = append(batch, domain.NodeRef{SpaceID: it.SpaceID, NodeUUID: it.NodeUUID})
			if len(batch) >= albumBatch {
				flush()
			}
		}
		return ctx.Err()
	})
	flush()
	if err != nil && ctx.Err() == nil {
		r.warn("albums.notFilled", map[string]any{"error": err.Error()}, "the albums were not all filled: "+err.Error())
	}
}

// albumID returns the album for a name: the one this job made, an existing one with that name, or a new one.
func (r *run) albumID(ctx context.Context, name string) string {
	if id, err := r.s.cfg.Store.GetImportAlbumID(ctx, r.job.ID, name); err == nil && id != "" {
		return id
	}
	a, ok, err := r.s.cfg.Albums.ByName(ctx, name)
	if err == nil && !ok {
		a, err = r.s.cfg.Albums.Create(ctx, name, nil)
		if err == nil {
			r.albumNew++
		}
	}
	if err != nil {
		r.warn("album.notCreated", map[string]any{"album": name, "error": err.Error()}, fmt.Sprintf("the album %q was not created: %v", name, err))
		return ""
	}
	_ = r.s.cfg.Store.SetImportAlbumID(ctx, r.job.ID, name, a.ID)
	return a.ID
}

// ---- end of the job ---------------------------------------------------------------------------

// deleteArchives removes the archives of the import folder after an import that had no error. Only archives that
// resolve inside the import folder are removed, never a folder or another file.
func (r *run) deleteArchives(ctx context.Context) {
	if !r.req.Rules.DeleteArchives || r.req.Source.Kind != domain.ImportModeFolder || r.req.Source.Root != RootImport {
		return
	}
	if r.tally.errors > 0 || len(r.extra) > 0 || len(r.bad) > 0 {
		r.warn("archives.kept", nil, "the archives were kept because some entries could not be imported")
		return
	}
	dir, err := r.s.rootDir(RootImport)
	if err != nil {
		return
	}
	for _, p := range r.req.Source.Paths {
		full, err := resolveUnder(dir, p)
		if err != nil {
			continue
		}
		fi, err := os.Lstat(full)
		if err != nil || !fi.Mode().IsRegular() || !IsArchiveName(fi.Name()) {
			continue
		}
		if err := os.Remove(full); err != nil {
			r.warn("archive.notDeleted", map[string]any{"archive": p, "error": err.Error()}, fmt.Sprintf("the archive %s could not be deleted: %v", p, err))
			continue
		}
		r.deleted = append(r.deleted, p)
	}
}

func (r *run) buildReport(ctx context.Context, j domain.ImportJob) Report {
	t := r.tally
	rep := Report{
		JobID: j.ID, Mode: j.Mode, DryRun: j.DryRun, Status: j.Status, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
		DurationSeconds: int64(j.FinishedAt.Sub(j.StartedAt).Seconds()),
		Imported:        t.imported, ImportedBytes: t.impBytes, Duplicates: t.duplicates, DuplicateBytes: t.dupBytes,
		UnsupportedBy: map[string]int{}, MetadataFiles: r.scan.metadata, AlbumsCreated: r.albumNew,
		Archives: []string{}, ArchivesDeleted: append([]string{}, r.deleted...), Warnings: append([]string{}, r.warnings...), WarningCodes: append([]Coded{}, r.warnCodes...), Resumed: r.resumed,
		UnsupportedCodes: map[string]Coded{}, Failure: r.failure,
	}
	for _, la := range r.archives {
		rep.Archives = append(rep.Archives, la.Name)
	}
	for reason, n := range r.scan.unsupported {
		rep.UnsupportedBy[reason] = n
		if c, ok := reasonCoded(reason); ok {
			rep.UnsupportedCodes[reason] = c
		}
		rep.Unsupported += n
	}
	rep.Errors = t.errors + len(r.extra)
	rep.ErrorList = append(append([]ReportError{}, t.errList...), r.extra...)
	if len(rep.ErrorList) > maxReportErrors {
		rep.ErrorList, rep.ErrorsTruncated = rep.ErrorList[:maxReportErrors], true
	}
	rep.Tree, rep.TreeTruncated = t.treeNodes(), t.treeTruncated
	names := map[string]string{}
	for i := range rep.Tree {
		sp := rep.Tree[i].Space
		if _, ok := names[sp]; !ok {
			names[sp], _ = r.s.cfg.Spaces.Check(ctx, sp, false)
		}
		rep.Tree[i].SpaceName = names[sp]
	}
	rep.Albums = make([]AlbumReport, 0, len(t.albums))
	for _, a := range t.albums {
		rep.Albums = append(rep.Albums, *a)
	}
	sort.Slice(rep.Albums, func(i, k int) bool { return rep.Albums[i].Name < rep.Albums[k].Name })

	// Destinations: what each needs and what is free. A simulation knows what is really new.
	rep.Destinations = []Destination{}
	add := func(id, folder string, bytes int64) {
		if id == "" {
			return
		}
		name, _ := r.s.cfg.Spaces.Check(ctx, id, false)
		free, err := r.s.cfg.Spaces.FreeBytes(ctx, id)
		if err != nil {
			free = -1
		}
		for i := range rep.Destinations {
			if rep.Destinations[i].Space == id { // photos and Drive in the same space
				rep.Destinations[i].RequiredBytes += bytes
				if rep.Destinations[i].Folder != folder {
					rep.Destinations[i].Folder += ", " + folder
				}
				return
			}
		}
		rep.Destinations = append(rep.Destinations, Destination{Space: id, SpaceName: name, Folder: folder, RequiredBytes: bytes, FreeBytes: free})
	}
	rules := r.req.Rules
	if r.dry {
		// A simulation records what it would write, per space.
		ph, dr := int64(0), int64(0)
		if rules.PhotosSpace != "" && rules.PhotosSpace == rules.DriveSpace {
			ph = t.bySpace[rules.PhotosSpace]
		} else {
			ph, dr = t.bySpace[rules.PhotosSpace], t.bySpace[rules.DriveSpace]
		}
		add(rules.PhotosSpace, "/"+rules.PhotosFolder, ph)
		add(rules.DriveSpace, "/"+rules.DriveFolder, dr)
	} else {
		add(rules.PhotosSpace, "/"+rules.PhotosFolder, r.scan.photosBytes)
		add(rules.DriveSpace, "/"+rules.DriveFolder, r.scan.driveBytes)
	}
	return rep
}

// notifyFinished tells the notification center how the job ended. An interrupted job (the server stopped) is not
// reported: it resumes by itself.
func (s *Service) notifyFinished(ctx context.Context, j domain.ImportJob, r *run) {
	if s.cfg.Notify == nil {
		return
	}
	n := domain.Notification{Kind: "import." + j.Status, Link: "/import", Severity: domain.SeverityInfo}
	n.Code = n.Kind
	what := "Import"
	if j.DryRun {
		what = "Import preview"
		n.Code = "import.preview." + j.Status
	}
	switch j.Status {
	case domain.ImportDone:
		n.Params = map[string]any{"imported": r.tally.imported, "duplicates": r.tally.duplicates, "errors": r.tally.errors + len(r.extra)}
		n.Title = what + " finished"
		n.Body = fmt.Sprintf("%d files imported, %d duplicates skipped, %d errors.", r.tally.imported, r.tally.duplicates, r.tally.errors+len(r.extra))
	case domain.ImportFailed:
		n.Title, n.Severity = what+" failed", domain.SeverityError
		n.Body = j.Error
		n.Params = map[string]any{"error": j.Error}
	case domain.ImportCanceled:
		n.Title = what + " canceled"
	default:
		return
	}
	s.cfg.Notify(ctx, n)
}
