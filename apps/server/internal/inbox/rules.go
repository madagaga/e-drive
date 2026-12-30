package inbox

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// Modes of a rule.
const (
	// ModeSimple selects the files by kind and by a text their name contains.
	ModeSimple = "simple"
	// ModePattern selects the files by a regular expression on their name; its named groups are variables of the target.
	ModePattern = "pattern"
)

// Kinds of a simple rule, besides the file classes (domain.FileClasses).
const (
	RuleKindAny    = "any"
	RuleKindPhotos = "photos" // images and videos
)

// MaxPatternLen bounds the length of a pattern and of a target.
const MaxPatternLen = 500

// Rule says where some files of the receiving folder belong. The target is a folder path whose parts may hold variables
// written <name>: <year>, <month> and <day>, and the named groups of the pattern.
type Rule struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`
	// Kind and Contains are the conditions of a simple rule.
	Kind     string `json:"kind"`
	Contains string `json:"contains"`
	// Pattern is the expression of a pattern rule, matched anywhere in the name, ignoring case.
	Pattern string `json:"pattern"`
	SpaceID string `json:"space_id"`
	Target  string `json:"target"`
}

// Codes of a RuleError.
const (
	RuleErrName     = "name"     // the rule has no name
	RuleErrCond     = "kind"     // unknown mode or kind
	RuleErrPattern  = "pattern"  // param detail: the pattern is empty or invalid
	RuleErrTarget   = "target"   // param detail: the target is not a valid folder path
	RuleErrVariable = "variable" // param name: the target uses a variable that nothing sets
	RuleErrSpace    = "space"    // the space does not exist
	RuleErrInside   = "inside"   // the target is inside the receiving folder
)

// RuleError is why a rule cannot be used, with a stable code for translation. It is a domain.ErrInvalid.
type RuleError struct {
	Code   string
	Params map[string]any
	Text   string
}

func (e *RuleError) Error() string { return e.Text }

// Unwrap makes it a domain.ErrInvalid.
func (e *RuleError) Unwrap() error { return domain.ErrInvalid }

var (
	variable = regexp.MustCompile(`<([A-Za-z_][A-Za-z0-9_]*)>`)
	dateVars = []string{"year", "month", "day"}
)

// Compiled is a rule ready to be matched.
type Compiled struct {
	Rule
	re *regexp.Regexp // nil for a simple rule
	// vars are the variables the target uses.
	vars     []string
	contains string
}

// Compile checks a rule (all but its name, its space and the place of its target, which need the instance).
func Compile(r Rule) (*Compiled, error) {
	c := &Compiled{Rule: r}
	groups := map[string]bool{}
	switch r.Mode {
	case ModeSimple:
		if r.Kind != RuleKindAny && r.Kind != RuleKindPhotos && !domain.IsFileClass(r.Kind) {
			return nil, &RuleError{Code: RuleErrCond, Text: fmt.Sprintf("unknown kind of files %q", r.Kind)}
		}
		c.contains = fold(strings.TrimSpace(r.Contains))
	case ModePattern:
		if strings.TrimSpace(r.Pattern) == "" || len(r.Pattern) > MaxPatternLen {
			return nil, patternError("it is empty or too long")
		}
		// Go's engine runs in linear time: no pattern can hang the server.
		re, err := regexp.Compile("(?i)" + r.Pattern)
		if err != nil {
			detail := strings.TrimPrefix(err.Error(), "error parsing regexp: ")
			return nil, patternError(strings.Replace(detail, "(?i)", "", 1))
		}
		c.re = re
		for _, g := range re.SubexpNames() {
			if g != "" {
				groups[g] = true
			}
		}
	default:
		return nil, &RuleError{Code: RuleErrCond, Text: fmt.Sprintf("unknown mode %q", r.Mode)}
	}
	if len(r.Target) > MaxPatternLen {
		return nil, targetError("it is too long")
	}
	for _, m := range variable.FindAllStringSubmatch(r.Target, -1) {
		if !groups[m[1]] && !slices.Contains(dateVars, m[1]) {
			return nil, &RuleError{Code: RuleErrVariable, Params: map[string]any{"name": m[1]}, Text: fmt.Sprintf("nothing sets the variable <%s> of the target", m[1])}
		}
		if !slices.Contains(c.vars, m[1]) {
			c.vars = append(c.vars, m[1])
		}
	}
	if strings.ContainsAny(variable.ReplaceAllString(r.Target, ""), "<>") {
		return nil, targetError("a variable is written <name>")
	}
	return c, nil
}

func patternError(detail string) *RuleError {
	return &RuleError{Code: RuleErrPattern, Params: map[string]any{"detail": detail}, Text: "invalid pattern: " + detail}
}

func targetError(detail string) *RuleError { return NewTargetError(detail) }

// NewTargetError reports a target that is not a valid folder path.
func NewTargetError(detail string) *RuleError {
	return &RuleError{Code: RuleErrTarget, Params: map[string]any{"detail": detail}, Text: "invalid target: " + detail}
}

// Sample returns the target with plausible values, to check that it makes a valid path.
func (c *Compiled) Sample() string {
	return c.expand(func(name string) string {
		switch name {
		case "year":
			return "2026"
		case "month", "day":
			return "12"
		}
		return "x"
	})
}

func (c *Compiled) expand(value func(string) string) string {
	return variable.ReplaceAllStringFunc(c.Target, func(v string) string { return value(v[1 : len(v)-1]) })
}

// Destination returns the folder where the rule sends the file called name, and whether the rule applies to it. taken is
// when the picture was taken (nil when unknown): it stands in for a date the name does not tell. A rule whose target
// needs a value the file does not have does not apply.
func (c *Compiled) Destination(name string, taken *time.Time) (string, bool) {
	values := map[string]string{}
	if c.re != nil {
		m := c.re.FindStringSubmatch(name)
		if m == nil {
			return "", false
		}
		for i, g := range c.re.SubexpNames() {
			// Several groups may share a name (alternatives): the one that took part wins.
			if v := strings.Trim(m[i], " ."); g != "" && v != "" {
				values[g] = v
			}
		}
		if !tidyDate(values) {
			return "", false
		}
	} else if !c.simpleMatch(name) {
		return "", false
	}
	for _, v := range c.vars {
		if values[v] != "" {
			continue
		}
		if !slices.Contains(dateVars, v) {
			return "", false
		}
		d, ok := DateInName(name)
		if !ok {
			if taken == nil {
				return "", false
			}
			d = taken.UTC()
		}
		switch v {
		case "year":
			values[v] = fmt.Sprintf("%04d", d.Year())
		case "month":
			values[v] = fmt.Sprintf("%02d", int(d.Month()))
		case "day":
			values[v] = fmt.Sprintf("%02d", d.Day())
		}
	}
	return c.expand(func(v string) string { return values[v] }), true
}

func (c *Compiled) simpleMatch(name string) bool {
	class := domain.FileKindOf(name)
	switch c.Kind {
	case RuleKindAny:
	case RuleKindPhotos:
		if class != domain.KindFilterImages && class != domain.KindFilterVideos {
			return false
		}
	default:
		if class != c.Kind {
			return false
		}
	}
	return c.contains == "" || strings.Contains(fold(name), c.contains)
}

// tidyDate pads the month and the day a pattern captured, and says whether they can be a date. Values that are not
// numbers (the name of a month) are left alone.
func tidyDate(values map[string]string) bool {
	num := func(key string, lo, hi int) (int, bool) {
		n, err := strconv.Atoi(values[key])
		if err != nil {
			return 0, true
		}
		if n < lo || n > hi {
			return 0, false
		}
		if key != "year" {
			values[key] = fmt.Sprintf("%02d", n)
		}
		return n, true
	}
	y, okY := num("year", 0, 9999)
	m, okM := num("month", 1, 12)
	d, okD := num("day", 1, 31)
	if !okY || !okM || !okD {
		return false
	}
	return y < 1000 || m == 0 || d == 0 || validDate(y, m, d)
}

func validDate(y, m, d int) bool {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return t.Year() == y && int(t.Month()) == m && t.Day() == d
}

// DateInName finds a date written year, month, day in a file name, the way cameras, phones and messaging apps do:
// 20261230 (alone or followed by the time), 2026-12-30, 2026_12_30, 2026.12.30, 2026 12 30. Years go from 1970 to 2099.
func DateInName(name string) (time.Time, bool) {
	s := stem(name)
	digits := func(i, n int) (int, bool) {
		if i+n > len(s) {
			return 0, false
		}
		v := 0
		for _, c := range []byte(s[i : i+n]) {
			if c < '0' || c > '9' {
				return 0, false
			}
			v = v*10 + int(c-'0')
		}
		return v, true
	}
	run := func(i int) int { // length of the run of digits at i
		n := 0
		for i+n < len(s) && s[i+n] >= '0' && s[i+n] <= '9' {
			n++
		}
		return n
	}
	for i := range len(s) {
		if i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
			continue // in the middle of a number
		}
		y, ok := digits(i, 4)
		if !ok || y < 1970 || y > 2099 {
			continue
		}
		j, sep := i+4, 0
		if j < len(s) && strings.IndexByte("-_. ", s[j]) >= 0 {
			sep = 1
		}
		m, okM := digits(j+sep, 2)
		k := j + sep + 2
		if !okM || (sep == 1 && (k >= len(s) || s[k] != s[j])) {
			continue
		}
		d, okD := digits(k+sep, 2)
		if !okD || !validDate(y, m, d) {
			continue
		}
		// What follows is not a digit, or is the time (hhmm, hhmmss, with milliseconds).
		if rest := run(k + sep + 2); rest != 0 && rest != 4 && rest != 6 && rest != 9 {
			continue
		}
		return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}
