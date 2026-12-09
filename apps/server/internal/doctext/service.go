package doctext

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

const (
	pendingBatch = 64
	// syncEvery is how often every space is looked at for new or changed documents, besides the kicks
	// of the scans.
	syncEvery = 5 * time.Minute
	// extractTimeout bounds the extraction of one file that is read in Go.
	extractTimeout = 60 * time.Second
)

// Config groups the service dependencies.
type Config struct {
	Spaces   domain.SpaceStore
	Nodes    domain.NodeStores
	Drivers  storage.Factory
	StateDir string // temporary copies live in <state>/tmp/doctext
	Log      *slog.Logger
	// PDF extracts the text of PDF files; nil means "detect pdftotext when Run starts".
	PDF PDFExtractor
	Now func() time.Time
}

// Service extracts the text of the documents of every space, one file at a time (a single worker,
// so that it never competes with the thumbnails for more than one core). The work items are the
// node_text rows with status pending, which the sync of each space creates for new and changed
// files. It is safe for concurrent use.
type Service struct {
	cfg Config

	mu    sync.Mutex
	pdf   PDFExtractor
	dirty map[string]struct{}
	wake  chan struct{}

	// Counters for Status.
	working atomic.Bool
	failed  atomic.Int64
	lastErr atomic.Value // string
}

// Status is a snapshot of the background work, for the status page.
type Status struct {
	// Working is true while a pass over the spaces runs.
	Working bool
	// Failed is the number of files whose text could not be extracted since the server started; LastError is the
	// latest reason.
	Failed    int
	LastError string
}

// Status returns the state of the extraction.
func (s *Service) Status() Status {
	msg, _ := s.lastErr.Load().(string)
	return Status{Working: s.working.Load(), Failed: int(s.failed.Load()), LastError: msg}
}

// New builds the service; call Run to start it.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{cfg: cfg, pdf: cfg.PDF, dirty: map[string]struct{}{}, wake: make(chan struct{}, 1)}
}

// Kick tells the service that a space has new or changed files.
func (s *Service) Kick(spaceID string) {
	s.mu.Lock()
	s.dirty[spaceID] = struct{}{}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) pdfTool() PDFExtractor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pdf
}

// Run blocks until ctx is canceled, extracting the text of the documents in the background.
func (s *Service) Run(ctx context.Context) {
	s.mu.Lock()
	if s.pdf == nil {
		s.mu.Unlock()
		tool := DetectPDF(ctx, s.cfg.Log)
		s.mu.Lock()
		s.pdf = tool
	}
	s.mu.Unlock()
	s.cfg.Log.Info("document text extraction started")
	s.IndexAll(ctx)
	t := time.NewTicker(syncEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			s.mu.Lock()
			only := s.dirty
			s.dirty = map[string]struct{}{}
			s.mu.Unlock()
			s.index(ctx, only)
		case <-t.C:
			s.IndexAll(ctx)
		}
	}
}

// IndexAll brings the text of every active space up to date and returns when nothing is pending.
func (s *Service) IndexAll(ctx context.Context) { s.index(ctx, nil) }

func (s *Service) index(ctx context.Context, only map[string]struct{}) {
	s.working.Store(true)
	defer s.working.Store(false)
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.cfg.Log.Warn("document text: list spaces", "err", err)
		}
		return
	}
	for _, sp := range spaces {
		if ctx.Err() != nil {
			return
		}
		if _, ok := only[sp.ID]; only != nil && !ok || sp.Status != domain.SpaceActive || sp.LastScanAt == nil {
			continue // a space that was never scanned has nothing indexed yet
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			s.cfg.Log.Warn("document text: open space", "space_id", sp.ID, "err", err)
			continue
		}
		if n, err := ns.SyncText(ctx, s.cfg.Now()); err != nil {
			if ctx.Err() == nil {
				s.cfg.Log.Warn("document text: sync", "space_id", sp.ID, "err", err)
			}
			continue
		} else if n > 0 {
			s.cfg.Log.Debug("documents to extract", "space_id", sp.ID, "files", n)
		}
		if t := s.pdfTool(); t != nil && t.Available() {
			if n, err := ns.RetryUnsupportedText(ctx, domain.TextPDF); err == nil && n > 0 {
				s.cfg.Log.Info("retrying PDF text after tool detection", "space_id", sp.ID, "files", n)
			}
		}
		s.drain(ctx, sp, ns)
	}
}

// drain extracts the pending files of a space, one batch after the other.
func (s *Service) drain(ctx context.Context, sp domain.Space, ns domain.NodeStore) {
	for ctx.Err() == nil {
		rows, err := ns.ListPendingText(ctx, pendingBatch)
		if err != nil {
			if ctx.Err() == nil {
				s.cfg.Log.Warn("document text: list pending", "space_id", sp.ID, "err", err)
			}
			return
		}
		if len(rows) == 0 {
			return
		}
		progress := false
		for _, row := range rows {
			if ctx.Err() != nil {
				return
			}
			if s.safeProcess(ctx, sp, ns, row) {
				progress = true
			}
		}
		if !progress {
			return // nothing could be stored (e.g. shutting down): do not spin
		}
	}
}

// safeProcess extracts one file and stores the result; it recovers from panics (a hostile file must
// not take the service down) and reports whether a result was stored.
func (s *Service) safeProcess(ctx context.Context, sp domain.Space, ns domain.NodeStore, row domain.TextInfo) (stored bool) {
	log := s.cfg.Log.With("space_id", sp.ID, "node", row.NodeUUID)
	defer func() {
		if p := recover(); p != nil {
			log.Error("document text: extractor panic", "panic", p)
			row.Status, row.Error, row.Text = domain.TextFailed, "internal error", ""
			stored = s.store(ctx, ns, row, log)
		}
	}()
	res, keep := s.process(ctx, sp, ns, row, log)
	if !keep {
		return false
	}
	return s.store(ctx, ns, res, log)
}

func (s *Service) store(ctx context.Context, ns domain.NodeStore, row domain.TextInfo, log *slog.Logger) bool {
	ok, err := ns.UpdateText(ctx, row)
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("document text: store result", "err", err)
		}
		return false
	}
	if ok && row.Status == domain.TextFailed {
		s.failed.Add(1)
		s.lastErr.Store(row.Error)
	}
	return ok
}

// process extracts the text of one file. keep is false when nothing must be stored (the file is
// gone, or the service is shutting down).
func (s *Service) process(ctx context.Context, sp domain.Space, ns domain.NodeStore, row domain.TextInfo, log *slog.Logger) (res domain.TextInfo, keep bool) {
	res = row
	_, p, err := ns.NodeByUUID(ctx, row.NodeUUID)
	if err != nil {
		return res, false // gone: the next sync drops the row
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		log.Warn("document text: open storage", "err", err)
		return res, false
	}
	f, obj, err := drv.Open(ctx, p)
	if err != nil {
		if ctx.Err() != nil {
			return res, false
		}
		res.Status, res.Error = domain.TextFailed, "open: "+firstLine(err.Error())
		return res, true
	}
	defer f.Close()

	text, err := s.extract(ctx, drv, f, obj, p, row.Source)
	if ctx.Err() != nil {
		return res, false // shutting down: leave the row pending
	}
	res.Text = text
	switch {
	case err == nil && text == "":
		res.Status = domain.TextEmpty
	case err == nil, errors.Is(err, ErrLimit) && text != "":
		res.Status = domain.TextDone // a limit hit after some text was found: keep what there is
		if err != nil {
			log.Debug("document text: partial", "err", err)
		}
	case errors.Is(err, ErrNoTool):
		res.Status, res.Error = domain.TextUnsupported, domain.TextErrToolPrefix+" "+firstLine(err.Error())
	case errors.Is(err, ErrTooLarge):
		res.Status, res.Error = domain.TextUnsupported, "size: "+firstLine(err.Error())
	case errors.Is(err, ErrBinary):
		res.Status, res.Error = domain.TextUnsupported, "format: "+firstLine(err.Error())
	default:
		log.Info("document text: extraction failed", "err", err)
		res.Status, res.Error = domain.TextFailed, firstLine(err.Error())
	}
	return res, true
}

func (s *Service) extract(ctx context.Context, drv storage.Driver, f storage.File, obj storage.Object, p, source string) (string, error) {
	switch source {
	case domain.TextPlain:
		ctx, cancel := context.WithTimeout(ctx, extractTimeout)
		defer cancel()
		return ExtractPlain(ctx, f, p)
	case domain.TextOffice:
		ctx, cancel := context.WithTimeout(ctx, extractTimeout)
		defer cancel()
		return ExtractOffice(ctx, &readerAt{f: f}, obj.Size)
	case domain.TextPDF:
		tool := s.pdfTool()
		if tool == nil || !tool.Available() {
			return "", fmt.Errorf("pdftotext is not installed: %w", ErrNoTool)
		}
		if obj.Size > MaxPDFInput {
			return "", fmt.Errorf("%d bytes: %w", obj.Size, ErrTooLarge)
		}
		src := ""
		if lp, ok := drv.(storage.LocalPather); ok {
			full, err := lp.LocalPath(p)
			if err != nil {
				return "", err
			}
			src = full
		} else {
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return "", err
			}
			tmp, err := copyToTemp(filepath.Join(s.cfg.StateDir, "tmp", "doctext"), f, ".pdf")
			if err != nil {
				return "", err
			}
			defer os.Remove(tmp)
			src = tmp
		}
		return tool.Extract(ctx, src)
	}
	return "", fmt.Errorf("unknown source %q: %w", source, ErrBinary)
}

// readerAt gives random access to an open file that is only seekable.
type readerAt struct {
	mu sync.Mutex
	f  io.ReadSeeker
}

func (r *readerAt) ReadAt(p []byte, off int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.f.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(r.f, p)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF // the io.ReaderAt contract for a short read at the end
	}
	return n, err
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}
