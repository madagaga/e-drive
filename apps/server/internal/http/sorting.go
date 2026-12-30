package http

import (
	"fmt"
	nethttp "net/http"

	"e-drive/internal/domain"
	"e-drive/internal/inbox"
	"e-drive/internal/jobs"
	"e-drive/internal/space"
)

func (d Deps) registerSorting(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/sorting-rules", d.listSortingRules)
	mux.HandleFunc("PUT /api/sorting-rules", d.putSortingRules)
	mux.HandleFunc("POST /api/sorting-rules/preview", d.previewSortingRule)
	mux.HandleFunc("POST /api/inbox/sort", d.sortInbox)
}

type sortingRulesJSON struct {
	Items []inbox.Rule `json:"items"`
}

func writeSortingRules(w nethttp.ResponseWriter, rules []inbox.Rule) {
	if rules == nil {
		rules = []inbox.Rule{}
	}
	writeJSON(w, nethttp.StatusOK, sortingRulesJSON{Items: rules})
}

func (d Deps) listSortingRules(w nethttp.ResponseWriter, r *nethttp.Request) {
	rules, err := d.Spaces.SortingRules(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeSortingRules(w, rules)
}

func (d Deps) putSortingRules(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body sortingRulesJSON
	if !d.decode(w, r, &body, false) {
		return
	}
	rules, err := d.Spaces.SetSortingRules(r.Context(), body.Items)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeSortingRules(w, rules)
}

type ruleProblemJSON struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
	Error  string         `json:"error"`
}

type ruleExampleJSON struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type rulePreviewJSON struct {
	Problem    *ruleProblemJSON  `json:"problem"`
	Matches    int               `json:"matches"`
	Total      int               `json:"total"`
	Examples   []ruleExampleJSON `json:"examples"`
	SamplePath *string           `json:"sample_path"`
}

func toRulePreviewJSON(p space.RulePreview) rulePreviewJSON {
	out := rulePreviewJSON{Matches: p.Matches, Total: p.Total, Examples: make([]ruleExampleJSON, 0, len(p.Examples))}
	if e := p.Problem; e != nil {
		out.Problem = &ruleProblemJSON{Code: e.Code, Params: e.Params, Error: e.Text}
		if out.Problem.Params == nil {
			out.Problem.Params = map[string]any{}
		}
	}
	for _, e := range p.Examples {
		out.Examples = append(out.Examples, ruleExampleJSON{Name: e.Name, Path: e.Path})
	}
	if p.Sample != "" {
		out.SamplePath = &p.Sample
	}
	return out
}

func (d Deps) previewSortingRule(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Rule   inbox.Rule `json:"rule"`
		Sample string     `json:"sample"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	res, err := d.Spaces.PreviewRule(r.Context(), body.Rule, body.Sample)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toRulePreviewJSON(res))
}

func (d Deps) sortInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Items []string `json:"items"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	if len(body.Items) == 0 || len(body.Items) > space.MaxSortItems {
		d.fail(w, r, fmt.Errorf("items must hold between 1 and %d entries: %w", space.MaxSortItems, domain.ErrInvalid))
		return
	}
	if d.Jobs == nil {
		d.fail(w, r, fmt.Errorf("background jobs are not available: %w", domain.ErrInvalid))
		return
	}
	d.startJob(w, r, jobs.KindInboxSort, jobs.SortParams{Items: body.Items})
}
