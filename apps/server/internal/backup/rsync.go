package backup

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Runner runs an external program. onLine receives each line of its standard output (rsync separates its progress
// updates with carriage returns, which count as line ends). The returned text is the tail of the standard error.
type Runner interface {
	Run(ctx context.Context, name string, args []string, onLine func(string)) (stderr string, err error)
}

type execRunner struct{}

const stderrTail = 4096

// tailBuffer keeps the last stderrTail bytes written to it.
type tailBuffer struct{ b []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 2*stderrTail {
		t.b = append([]byte(nil), t.b[len(t.b)-stderrTail:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	b := t.b
	if len(b) > stderrTail {
		b = b[len(b)-stderrTail:]
	}
	return strings.TrimSpace(string(b))
}

func (execRunner) Run(ctx context.Context, name string, args []string, onLine func(string)) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var errb tailBuffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start %s: %w", name, err)
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	sc.Split(splitLines)
	for sc.Scan() {
		if onLine != nil {
			onLine(sc.Text())
		}
	}
	_, _ = bufio.NewReader(out).WriteTo(discard{}) // drain what the scanner could not read
	err = cmd.Wait()
	if ctx.Err() != nil {
		return errb.String(), ctx.Err()
	}
	return errb.String(), err
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// splitLines splits at \n or \r.
func splitLines(data []byte, atEOF bool) (int, []byte, error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

var (
	progressRe = regexp.MustCompile(`^\s*([\d,]+)\s+\d+%`)
	statsRe    = regexp.MustCompile(`^Total transferred file size:\s*([\d,.]+)`)
)

// parseProgress reads the bytes transferred so far from a "--info=progress2" line.
func parseProgress(line string) (int64, bool) {
	m := progressRe.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	return n, err == nil
}

// parseTransferred reads "Total transferred file size: 1,234 bytes" of "--stats" (rsync 3.x also writes
// "1.23K" style sizes when it humanizes; "--no-human-readable" keeps digits).
func parseTransferred(line string) (int64, bool) {
	m := statsRe.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	s := strings.ReplaceAll(m[1], ",", "")
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// rsyncJob is one rsync invocation.
type rsyncJob struct {
	src, dst string
	// rsh is the value of -e for a remote end, "" for local copies.
	rsh      string
	linkDest string
	excludes []string
}

// args builds the command line. -a without owner and group (a non-root user cannot chown), -s so that a remote
// path is never read by the remote shell, --mkpath to create the destination directory.
func (j rsyncJob) args() []string {
	a := []string{"-rlptD", "--mkpath", "--no-human-readable", "--info=progress2,stats2"}
	if j.rsh != "" {
		a = append(a, "-s", "-e", j.rsh)
	}
	if j.linkDest != "" {
		a = append(a, "--link-dest="+j.linkDest)
	}
	for _, e := range j.excludes {
		a = append(a, "--exclude="+e)
	}
	return append(a, "--", j.src, j.dst)
}

// rsync exit codes that are not failures: 24 means that source files vanished while they were read.
func rsyncOK(err error) bool { return err == nil || exitCode(err) == 24 }

// exitCode returns the exit code of a failed program (*exec.ExitError or any error with an ExitCode method), -1
// when it did not run.
func exitCode(err error) int {
	var ee interface{ ExitCode() int }
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}
