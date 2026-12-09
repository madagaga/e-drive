// Command notices generates THIRD_PARTY_NOTICES.md and enforces the licence allow-list.
//
// It collects the third-party code shipped in e-drive:
//   - the Go modules linked into the server binary (go list -deps, amd64 and arm64);
//   - the production dependencies of the web UI (read from a node_modules produced by
//     "bun install --production"), bundled into the binary;
//   - the Alpine packages of the Docker image (read from /lib/apk/db/installed), which are
//     separate programs started as processes.
//
// It is meant to run through scripts/gen-notices.sh (Docker). The output is deterministic.
// The exit status is non-zero when a licence is not on the allow-list.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type licenseText struct {
	File string
	Text string
}

type component struct {
	Name      string
	Version   string
	License   string // SPDX expression
	URL       string
	Copyright []string
	Texts     []licenseText
}

// allowed lists the SPDX identifiers that may be linked into (or bundled with) the AGPL-3.0 binary:
// permissive licences, plus MPL-2.0 (file-level copyleft, compatible with AGPL-3.0 through its secondary
// licence clause).
var allowed = map[string]bool{
	"MIT": true, "MIT-0": true, "BSD-2-Clause": true, "BSD-3-Clause": true, "Apache-2.0": true, "ISC": true,
	"MPL-2.0": true, "0BSD": true, "Unlicense": true, "CC0-1.0": true, "Zlib": true, "blessing": true,
	"BlueOak-1.0.0": true, "Python-2.0": true, "Public-Domain": true,
}

// deniedSystem lists what the Docker image must not contain (separate programs: GPL/LGPL are fine there).
var deniedSystem = []string{"proprietary", "sspl", "busl", "commons-clause", "unknown", "cc-by-nc", "unlicensed"}

var (
	wsRe        = regexp.MustCompile(`\s+`)
	copyrightRe = regexp.MustCompile(`(?im)^[ \t#*/>-]*(?:copyright|\(c\)|©)[^\n]*`)
	licenseFile = regexp.MustCompile(`(?i)^(licen[sc]e|copying|unlicen[sc]e|notice)([-._].*)?$`)
)

func main() {
	root := flag.String("root", ".", "repository root")
	webModules := flag.String("web", "", "directory holding package.json and node_modules of a production install")
	apkDB := flag.String("apk", "", "apk installed database of the image")
	flag.Parse()
	if err := run(*root, *webModules, *apkDB); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

func run(root, webDir, apkDB string) error {
	goComps, err := goModules(root)
	if err != nil {
		return fmt.Errorf("go modules: %w", err)
	}
	webComps, err := webPackages(webDir)
	if err != nil {
		return fmt.Errorf("web packages: %w", err)
	}
	sysComps, err := apkPackages(apkDB)
	if err != nil {
		return fmt.Errorf("apk packages: %w", err)
	}

	var problems []string
	for _, c := range append(append([]component{}, goComps...), webComps...) {
		if !expressionAllowed(c.License) {
			problems = append(problems, fmt.Sprintf("%s %s: licence %q is not on the allow-list", c.Name, c.Version, c.License))
		}
	}
	for _, c := range sysComps {
		l := strings.ToLower(c.License)
		bad := l == ""
		for _, d := range deniedSystem {
			bad = bad || strings.Contains(l, d)
		}
		if bad {
			problems = append(problems, fmt.Sprintf("image package %s: licence %q is not acceptable", c.Name, c.License))
		}
	}
	doc := render(goComps, webComps, sysComps)
	for _, p := range []string{
		filepath.Join(root, "THIRD_PARTY_NOTICES.md"),
		filepath.Join(root, "apps", "server", "internal", "licenses", "THIRD_PARTY_NOTICES.md"),
	} {
		if err := os.WriteFile(p, []byte(doc), 0o644); err != nil { //nolint:gosec // a public document
			return err
		}
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "LICENCE PROBLEM:", p)
		}
		return fmt.Errorf("%d licence problem(s)", len(problems))
	}
	fmt.Printf("notices: %d Go modules, %d web packages, %d image packages\n", len(goComps), len(webComps), len(sysComps))
	return nil
}

// ---- licence detection -------------------------------------------------------------------------------------

func detect(text string) string {
	t := strings.ToLower(wsRe.ReplaceAllString(text, " "))
	has := func(s string) bool { return strings.Contains(t, s) }
	switch {
	case has("gnu affero general public license"):
		return "AGPL-3.0"
	case has("gnu lesser general public license"):
		if has("version 2.1") {
			return "LGPL-2.1"
		}
		return "LGPL-3.0"
	case has("gnu general public license"):
		if has("version 2, june 1991") {
			return "GPL-2.0"
		}
		return "GPL-3.0"
	case has("mozilla public license") && has("version 2.0"):
		return "MPL-2.0"
	case has("apache license") && has("version 2.0"):
		return "Apache-2.0"
	case has("permission to use, copy, modify, and/or distribute this software for any purpose with or without fee"):
		return "ISC"
	case has("permission is hereby granted, free of charge") && has("the software is provided \"as is\""):
		return "MIT"
	case has("redistribution and use in source and binary forms"):
		switch {
		case has("all advertising materials"):
			return "BSD-4-Clause"
		case has("neither the name") || has("endorse or promote"):
			return "BSD-3-Clause"
		default:
			return "BSD-2-Clause"
		}
	case has("this is free and unencumbered software released into the public domain"):
		return "Unlicense"
	case has("in place of a legal notice, here is a blessing"):
		return "blessing"
	case has("sqlite is public domain"):
		return "Public-Domain"
	case has("altered source versions must be plainly marked"):
		return "Zlib"
	case has("cc0 1.0 universal"):
		return "CC0-1.0"
	}
	return "UNKNOWN"
}

func copyrights(texts []licenseText) []string {
	seen := map[string]bool{}
	var out []string
	for _, lt := range texts {
		for _, m := range copyrightRe.FindAllString(lt.Text, -1) {
			m = strings.TrimSpace(wsRe.ReplaceAllString(m, " "))
			if len(m) > 200 {
				m = m[:200]
			}
			// Skip the standard sentences that merely start with the word.
			if strings.HasPrefix(strings.ToLower(m), "copyright holder") || strings.HasPrefix(strings.ToLower(m), "copyright notice") ||
				strings.HasPrefix(strings.ToLower(m), "copyright and") || strings.HasPrefix(strings.ToLower(m), "copyright owner") {
				continue
			}
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
			if len(out) == 4 {
				return out
			}
		}
	}
	return out
}

func readLicenseFiles(dir string) []licenseText {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []licenseText
	for _, e := range entries {
		// LICENSE-3RD-PARTY.md only explains the notices (modernc.org/sqlite); LICENSE-LOGO credits a picture.
		up := strings.ToUpper(e.Name())
		if e.IsDir() || !licenseFile.MatchString(e.Name()) || strings.Contains(up, "3RD-PARTY") || strings.Contains(up, "LOGO") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, licenseText{File: e.Name(), Text: strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

func detectAll(texts []licenseText) string {
	set := map[string]bool{}
	for _, lt := range texts {
		if strings.HasPrefix(strings.ToUpper(lt.File), "NOTICE") {
			continue // a NOTICE file does not state the licence
		}
		set[detect(lt.Text)] = true
	}
	var ids []string
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return "UNKNOWN"
	}
	return strings.Join(ids, " AND ")
}

// ---- SPDX expressions --------------------------------------------------------------------------------------

// expressionAllowed evaluates an SPDX expression (AND binds tighter than OR) against the allow-list.
func expressionAllowed(expr string) bool {
	toks := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(expr))
	pos := 0
	var parseOr func() bool
	parseAtom := func() bool {
		if pos >= len(toks) {
			return false
		}
		tok := toks[pos]
		pos++
		if tok == "(" {
			v := parseOr()
			if pos < len(toks) && toks[pos] == ")" {
				pos++
			}
			return v
		}
		return allowed[strings.TrimSuffix(tok, "+")]
	}
	parseAnd := func() bool {
		v := parseAtom()
		for pos < len(toks) && strings.EqualFold(toks[pos], "AND") {
			pos++
			v = parseAtom() && v
		}
		return v
	}
	parseOr = func() bool {
		v := parseAnd()
		for pos < len(toks) && strings.EqualFold(toks[pos], "OR") {
			pos++
			v = parseAnd() || v
		}
		return v
	}
	return parseOr() && pos == len(toks)
}

// ---- Go modules --------------------------------------------------------------------------------------------

func goModules(root string) ([]component, error) {
	byPath := map[string]component{}
	for _, arch := range []string{"amd64", "arm64"} {
		cmd := exec.Command("go", "list", "-deps", "-json=ImportPath,Standard,Module", "./cmd/edrive")
		cmd.Dir = filepath.Join(root, "apps", "server")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list (%s): %w: %s", arch, err, stderr.String())
		}
		dec := json.NewDecoder(bytes.NewReader(out))
		for dec.More() {
			var p struct {
				Standard bool
				Module   *struct {
					Path    string
					Version string
					Dir     string
					Main    bool
				}
			}
			if err := dec.Decode(&p); err != nil {
				return nil, err
			}
			if p.Standard || p.Module == nil || p.Module.Main {
				continue
			}
			if _, ok := byPath[p.Module.Path]; ok {
				continue
			}
			texts := readLicenseFiles(p.Module.Dir)
			byPath[p.Module.Path] = component{
				Name: p.Module.Path, Version: p.Module.Version, License: detectAll(texts),
				URL: "https://pkg.go.dev/" + p.Module.Path, Copyright: copyrights(texts), Texts: texts,
			}
		}
	}
	// The standard library is linked into every binary.
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, err
	}
	std := readLicenseFiles(strings.TrimSpace(string(goroot)))
	byPath["Go standard library"] = component{
		Name: "Go standard library", Version: "see apps/server/go.mod", License: detectAll(std),
		URL: "https://go.dev/", Copyright: copyrights(std), Texts: std,
	}
	return sortedComponents(byPath), nil
}

func sortedComponents(m map[string]component) []component {
	out := make([]component, 0, len(m))
	for _, c := range m {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ---- web packages ------------------------------------------------------------------------------------------

type packageJSON struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	License              json.RawMessage   `json:"license"`
	Licenses             json.RawMessage   `json:"licenses"`
	Repository           json.RawMessage   `json:"repository"`
	Homepage             string            `json:"homepage"`
	Author               json.RawMessage   `json:"author"`
	Dependencies         map[string]string `json:"dependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

func rawLicense(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &o) == nil && o.Type != "" {
		return o.Type
	}
	var arr []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &arr) == nil {
		var ts []string
		for _, a := range arr {
			ts = append(ts, a.Type)
		}
		return strings.Join(ts, " OR ")
	}
	return ""
}

func authorName(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return o.Name
	}
	return ""
}

func repoURL(p packageJSON) string {
	var u string
	var s string
	if json.Unmarshal(p.Repository, &s) == nil {
		u = s
	} else {
		var o struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(p.Repository, &o) == nil {
			u = o.URL
		}
	}
	u = strings.TrimPrefix(u, "git+")
	u = strings.TrimSuffix(u, ".git")
	u = strings.Replace(u, "git://", "https://", 1)
	u = strings.Replace(u, "ssh://git@", "https://", 1)
	if strings.HasPrefix(u, "github:") {
		u = "https://github.com/" + strings.TrimPrefix(u, "github:")
	}
	if u == "" || !strings.HasPrefix(u, "https://") {
		if p.Homepage != "" {
			return p.Homepage
		}
		return "https://www.npmjs.com/package/" + p.Name
	}
	return u
}

func webPackages(dir string) ([]component, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, err
	}
	var rootPkg packageJSON
	if err := json.Unmarshal(raw, &rootPkg); err != nil {
		return nil, err
	}
	found := map[string]component{} // keyed by name@version
	visited := map[string]bool{}    // package directories
	var walk func(from string, deps map[string]string, optional bool) error
	walk = func(from string, deps map[string]string, optional bool) error {
		for name := range deps {
			pdir := resolve(dir, from, name)
			if pdir == "" {
				if optional {
					continue
				}
				return fmt.Errorf("package %s (required by %s) not found in node_modules", name, from)
			}
			if visited[pdir] {
				continue
			}
			visited[pdir] = true
			b, err := os.ReadFile(filepath.Join(pdir, "package.json"))
			if err != nil {
				return err
			}
			var p packageJSON
			if err := json.Unmarshal(b, &p); err != nil {
				return fmt.Errorf("%s: %w", pdir, err)
			}
			texts := readLicenseFiles(pdir)
			lic := rawLicense(p.License)
			if lic == "" {
				lic = rawLicense(p.Licenses)
			}
			if lic == "" {
				lic = detectAll(texts)
			}
			cr := copyrights(texts)
			if len(cr) == 0 {
				if a := authorName(p.Author); a != "" {
					cr = []string{"Author: " + a} // no copyright line in the package: name the author
				}
			}
			found[p.Name+"@"+p.Version] = component{
				Name: p.Name, Version: p.Version, License: lic, URL: repoURL(p), Copyright: cr, Texts: texts,
			}
			if err := walk(pdir, p.Dependencies, false); err != nil {
				return err
			}
			if err := walk(pdir, p.OptionalDependencies, true); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(dir, rootPkg.Dependencies, false); err != nil {
		return nil, err
	}
	return sortedComponents(found), nil
}

// resolve finds the package directory of name as Node would from a package directory: its own
// node_modules, then those of its ancestors up to the project directory.
func resolve(top, from, name string) string {
	for d := from; ; d = filepath.Dir(d) {
		cand := filepath.Join(d, "node_modules", filepath.FromSlash(name))
		if _, err := os.Stat(filepath.Join(cand, "package.json")); err == nil {
			return cand
		}
		if d == top || filepath.Dir(d) == d {
			return ""
		}
	}
}

// ---- Alpine packages ---------------------------------------------------------------------------------------

func apkPackages(path string) ([]component, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	byName := map[string]component{}
	for _, rec := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n\n") {
		var c component
		for _, line := range strings.Split(rec, "\n") {
			if len(line) < 2 || line[1] != ':' {
				continue
			}
			v := line[2:]
			switch line[0] {
			case 'P':
				c.Name = v
			case 'L':
				c.License = v
			case 'U':
				c.URL = v
			}
		}
		if c.Name != "" {
			byName[c.Name] = c
		}
	}
	return sortedComponents(byName), nil
}

// ---- rendering ---------------------------------------------------------------------------------------------

func cell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}

func render(goComps, webComps, sysComps []component) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }

	w("# Third-party notices\n\n")
	w("e-drive is licensed under the GNU Affero General Public License v3.0 (see `LICENSE`). It includes or uses the\n")
	w("third-party components listed below, each under its own licence. This file is generated: do not edit it by hand.\n")
	w("Regenerate it with `scripts/gen-notices.sh` (Docker required); CI fails when it is out of date or when a licence is\n")
	w("not on the allow-list.\n\n")

	// Summary by licence of what is linked into the binary.
	count := map[string]int{}
	for _, c := range append(append([]component{}, goComps...), webComps...) {
		count[c.License]++
	}
	var lics []string
	for l := range count {
		lics = append(lics, l)
	}
	sort.Strings(lics)
	w("## Summary\n\n")
	w("Code linked into or bundled with the `edrive` binary (%d Go modules, %d web packages):\n\n", len(goComps), len(webComps))
	w("| Licence | Components |\n|---|---|\n")
	for _, l := range lics {
		w("| %s | %d |\n", cell(l), count[l])
	}
	w("\nAll of them are permissive licences, compatible with distributing the combined binary under AGPL-3.0 (an allow-list\n")
	w("enforced by the generator rejects any other or unknown licence). The Alpine packages of the Docker image are\n")
	w("separate programs (see below).\n\n")

	table := func(title, intro string, comps []component) {
		w("## %s\n\n%s\n\n", title, intro)
		w("| Component | Version | Licence | Copyright | URL |\n|---|---|---|---|---|\n")
		for _, c := range comps {
			w("| %s | %s | %s | %s | %s |\n", cell(c.Name), cell(c.Version), cell(c.License), cell(strings.Join(c.Copyright, "; ")), c.URL)
		}
		w("\n")
	}
	table("Go modules", "Linked into the server binary (`go list -deps ./cmd/edrive`, linux/amd64 and linux/arm64, `CGO_ENABLED=0`).\n"+
		"`modernc.org/sqlite` and `modernc.org/libc` are transpilations of SQLite (public domain, \"blessing\") and of the C library; "+
		"their licence files are listed with the module.", goComps)
	table("Web interface", "Production dependencies of `apps/web` (the full closure of `dependencies`), bundled into the binary by Vite. "+
		"Development tools (Vite, Vitest, TypeScript...) are not shipped.", webComps)

	w("## Docker image packages\n\n")
	w("The official image (`deploy/app/Dockerfile`, Alpine 3.20) installs the packages below. They are **separate programs**\n")
	w("(`vipsthumbnail`, `ffmpeg`, `pdftotext`, `rsync`, `ssh`...) that e-drive starts as child processes and talks to through\n")
	w("command-line arguments and pipes: they are not linked into the `edrive` binary, which is also published on its own. Shipping\n")
	w("them next to it in one image is mere aggregation and does not extend their licences (GPL or LGPL included) to e-drive.\n")
	w("The corresponding sources of each package are those of the Alpine Linux package (<https://pkgs.alpinelinux.org>) and of the\n")
	w("upstream project listed here. Versions follow the Alpine 3.20 repository and are not repeated.\n\n")
	var copyleft []string
	for _, c := range sysComps {
		if strings.Contains(c.License, "GPL") {
			copyleft = append(copyleft, c.Name)
		}
	}
	w("%d packages carry a GPL-family licence (GPL, LGPL or AGPL): %s.\n\n", len(copyleft), strings.Join(copyleft, ", "))
	w("| Package | Licence | URL |\n|---|---|---|\n")
	for _, c := range sysComps {
		w("| %s | %s | %s |\n", cell(c.Name), cell(c.License), c.URL)
	}
	w("\n")

	w("## Licence texts\n\nThe licence and notice files of the Go modules and web packages above, as shipped by their authors.\n\n")
	seen := map[[32]byte]string{}
	for _, group := range [][]component{goComps, webComps} {
		for _, c := range group {
			w("### %s %s\n\n", c.Name, c.Version)
			if len(c.Texts) == 0 {
				w("No licence file in the package; licence declared in its metadata: %s.\n\n", c.License)
				continue
			}
			for _, t := range c.Texts {
				h := sha256.Sum256([]byte(t.Text))
				if prev, ok := seen[h]; ok {
					w("`%s`: same text as %s.\n\n", t.File, prev)
					continue
				}
				seen[h] = c.Name + " " + c.Version
				w("`%s`\n\n~~~~text\n%s\n~~~~\n\n", t.File, t.Text)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}
