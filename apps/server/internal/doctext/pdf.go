package doctext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Limits of the PDF extraction.
const (
	// PDFPages is the number of pages read from the start of a document.
	PDFPages = 20
	// MaxPDFInput is the largest PDF handed to the tool.
	MaxPDFInput = 200 << 20
	// PDFTimeout kills the tool after that long.
	PDFTimeout = 30 * time.Second
	maxStderr  = 512
)

// PDFExtractor turns a PDF file into text.
type PDFExtractor interface {
	// Available reports whether the tool is installed.
	Available() bool
	// Extract returns the text of the first pages of the PDF file at the OS path src, capped at
	// MaxText bytes. Errors wrap ErrNoTool when the tool is missing.
	Extract(ctx context.Context, src string) (string, error)
}

// Pdftotext runs pdftotext (poppler-utils) as an external, niced, time-limited process.
type Pdftotext struct {
	exe  string // "" when missing
	nice string
}

var _ PDFExtractor = (*Pdftotext)(nil)

// DetectPDF looks for pdftotext in the PATH. When it is missing a WARN is logged and the PDFs are left
// unsupported: the application keeps working.
func DetectPDF(ctx context.Context, log *slog.Logger) *Pdftotext {
	t := &Pdftotext{}
	if p, err := exec.LookPath("pdftotext"); err == nil {
		t.exe = p
		log.Info("documents: pdftotext found", "path", p, "version", pdftotextVersion(ctx, p))
	} else {
		log.Warn("documents: pdftotext not found, the text of PDF files is not indexed (install poppler-utils: apk add poppler-utils / apt install poppler-utils)")
	}
	if runtime.GOOS == "linux" {
		if p, err := exec.LookPath("nice"); err == nil {
			t.nice = p
		}
	}
	return t
}

func pdftotextVersion(ctx context.Context, exe string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// pdftotext prints its version on stderr.
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, exe, "-v")
	cmd.Stderr = &stderr
	_ = cmd.Run()
	line, _, _ := strings.Cut(stderr.String(), "\n")
	return strings.TrimSpace(line)
}

// Available implements PDFExtractor.
func (t *Pdftotext) Available() bool { return t.exe != "" }

// Extract implements PDFExtractor. The text is streamed from the tool's stdout into a capped
// collector; when the cap is reached the process is killed (what was read is the result).
func (t *Pdftotext) Extract(ctx context.Context, src string) (string, error) {
	if t.exe == "" {
		return "", fmt.Errorf("pdftotext is not installed: %w", ErrNoTool)
	}
	ctx, cancel := context.WithTimeout(ctx, PDFTimeout)
	defer cancel()
	args := []string{"-l", fmt.Sprint(PDFPages), "-enc", "UTF-8", "-nopgbrk", "-q", src, "-"}
	exe := t.exe
	if t.nice != "" {
		args = append([]string{"-n", "10", exe}, args...)
		exe = t.nice
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &limitedBuffer{buf: &stderr, max: maxStderr}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start pdftotext: %w", err)
	}
	c := newCollector(MaxText)
	_, copyErr := io.Copy(c, out)
	if errors.Is(copyErr, errFull) {
		cancel() // enough text: stop the tool
	}
	waitErr := cmd.Wait()
	switch {
	case errors.Is(copyErr, errFull):
		return c.String(), nil
	case ctx.Err() != nil:
		if err := parentErr(ctx); err != nil {
			return "", err
		}
		return "", fmt.Errorf("pdftotext timed out after %s", PDFTimeout)
	case waitErr != nil:
		return "", fmt.Errorf("pdftotext: %w: %s", waitErr, strings.TrimSpace(stderr.String()))
	case copyErr != nil:
		return "", copyErr
	}
	return c.String(), nil
}

// parentErr returns the cancellation of the caller's context, nil when only the timeout fired.
func parentErr(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), context.Canceled) {
		return context.Canceled
	}
	return nil
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// copyToTemp writes a copy of r into a new file of dir and returns its path (the caller removes it).
func copyToTemp(dir string, r io.Reader, ext string) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "doc-*"+filepath.Ext(ext))
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, io.LimitReader(r, MaxPDFInput+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
