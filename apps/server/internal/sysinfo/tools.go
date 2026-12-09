package sysinfo

import (
	"bytes"
	"context"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Tool describes an optional external program and what it enables.
type Tool struct {
	Name    string
	Enables string
	Found   bool
	Path    string
	Version string
}

type toolSpec struct {
	name, enables string
	versionArgs   []string
	// stderr reads the version from stderr (pdftotext prints it there).
	stderr bool
}

var toolSpecs = []toolSpec{
	{name: "vipsthumbnail", enables: "Thumbnails of pictures", versionArgs: []string{"--vips-version"}},
	{name: "ffmpeg", enables: "Posters of videos", versionArgs: []string{"-version"}},
	{name: "pdftotext", enables: "Search inside PDF files", versionArgs: []string{"-v"}, stderr: true},
}

var versionRe = regexp.MustCompile(`\d+(\.\d+)+\S*`)

// ToolCacheTTL is how long the result of the detection is reused: tools are installed rarely.
const ToolCacheTTL = 5 * time.Minute

// ToolDetector finds the external tools in the PATH, caching the answer.
type ToolDetector struct {
	// Lookup finds an executable (exec.LookPath when nil); Version runs it for its version line.
	Lookup  func(name string) (string, error)
	Version func(ctx context.Context, path string, args []string, stderr bool) string
	Now     func() time.Time

	mu      sync.Mutex
	last    []Tool
	at      time.Time
	lastOpt []Tool
	atOpt   time.Time
}

// optionalSpecs are the tools of features that are off by default (the integrated backup). They never raise an
// alert when they are missing; the page of the feature explains it.
var optionalSpecs = []toolSpec{
	{name: "rsync", enables: "Backup to another disk or machine", versionArgs: []string{"--version"}},
	{name: "ssh", enables: "Backup to another machine over SSH", versionArgs: []string{"-V"}, stderr: true},
}

// Tools returns the state of every tool, detecting again when the cached answer is older than ToolCacheTTL.
func (d *ToolDetector) Tools(ctx context.Context) []Tool {
	d.mu.Lock()
	defer d.mu.Unlock()
	out, at := d.detect(ctx, toolSpecs, d.last, d.at)
	d.last, d.at = out, at
	return append([]Tool(nil), out...)
}

// Optional returns the state of the tools of optional features (rsync, ssh), cached like Tools.
func (d *ToolDetector) Optional(ctx context.Context) []Tool {
	d.mu.Lock()
	defer d.mu.Unlock()
	out, at := d.detect(ctx, optionalSpecs, d.lastOpt, d.atOpt)
	d.lastOpt, d.atOpt = out, at
	return append([]Tool(nil), out...)
}

// detect returns the cached tools when they are recent enough, else detects specs again.
func (d *ToolDetector) detect(ctx context.Context, specs []toolSpec, cached []Tool, cachedAt time.Time) ([]Tool, time.Time) {
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	if cached != nil && now().Sub(cachedAt) < ToolCacheTTL {
		return cached, cachedAt
	}
	lookup, version := d.Lookup, d.Version
	if lookup == nil {
		lookup = exec.LookPath
	}
	if version == nil {
		version = runVersion
	}
	out := make([]Tool, 0, len(specs))
	for _, s := range specs {
		t := Tool{Name: s.name, Enables: s.enables}
		if p, err := lookup(s.name); err == nil {
			t.Found, t.Path = true, p
			t.Version = version(ctx, p, s.versionArgs, s.stderr)
		}
		out = append(out, t)
	}
	return out, now()
}

func runVersion(ctx context.Context, path string, args []string, stderr bool) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout, cmd.Stderr = &out, &errb
	_ = cmd.Run() // some tools exit non-zero on a version request
	text := out.String()
	if stderr || strings.TrimSpace(text) == "" {
		text = errb.String()
	}
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if v := versionRe.FindString(line); v != "" {
		return v
	}
	return strings.TrimSpace(line)
}
