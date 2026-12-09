// Command openapicheck verifies that an OpenAPI document parses as YAML, has no
// duplicate mapping keys, and that every local "#/components/..." $ref resolves.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: openapicheck <openapi.yaml>")
		os.Exit(2)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(1)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		fmt.Fprintln(os.Stderr, "parse:", err)
		os.Exit(1)
	}
	var doc map[string]any
	if err := root.Decode(&doc); err != nil {
		fmt.Fprintln(os.Stderr, "decode:", err)
		os.Exit(1)
	}

	var problems []string
	var refs []string
	collectRefs(doc, &refs)
	for _, ref := range refs {
		if !strings.HasPrefix(ref, "#/components/") {
			if strings.HasPrefix(ref, "#/") {
				problems = append(problems, "unsupported local ref: "+ref)
			}
			continue
		}
		if !resolve(doc, strings.Split(strings.TrimPrefix(ref, "#/"), "/")) {
			problems = append(problems, "unresolved ref: "+ref)
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
	paths, _ := doc["paths"].(map[string]any)
	fmt.Printf("ok: %d paths, %d refs checked\n", len(paths), len(refs))
}

func collectRefs(v any, out *[]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if s, ok := child.(string); ok && k == "$ref" {
				*out = append(*out, s)
				continue
			}
			collectRefs(child, out)
		}
	case []any:
		for _, child := range t {
			collectRefs(child, out)
		}
	}
}

func resolve(doc any, parts []string) bool {
	cur := doc
	for _, p := range parts {
		p = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if cur, ok = m[p]; !ok {
			return false
		}
	}
	return true
}
