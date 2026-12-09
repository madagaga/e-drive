package importer

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"

	"e-drive/internal/domain"
)

func nodeOf(nodes []TreeNode, space, path string) *TreeNode {
	for i := range nodes {
		if nodes[i].Space == space && nodes[i].Path == path {
			return &nodes[i]
		}
	}
	return nil
}

func TestTreeLevelsAndDuplicates(t *testing.T) {
	tl := newTally()
	tl.addTree("s", "Drive", "Drive", 10, false)
	tl.addTree("s", "Drive", "Drive/A", 20, false)
	tl.addTree("s", "Drive", "Drive/A", 5, true)
	tl.addTree("s", "Drive", "Drive/A/B/C", 1, false)     // level 3: kept
	tl.addTree("s", "Drive", "Drive/A/B/C/D/E", 2, false) // deeper: counted in Drive/A/B/C
	tl.addTree("s", "Drive", "Drive/A/B/C/D", 4, true)    // deeper duplicate: counted there too
	tl.addTree("other", "", "Photos/2020", 7, false)      // another space, no destination folder
	tl.addTree("other", "", "a/b/c/d", 8, false)          // cut at 3 levels below the root of the space
	tl.addTree("other", "", "", 9, false)                 // the root itself
	tl.addTree("s", "Drive", "Elsewhere", 1, false)       // not under the destination: ignored
	got := tl.treeNodes()
	want := []TreeNode{
		{Space: "other", Path: "", Files: 1, Bytes: 9},
		{Space: "other", Path: "Photos/2020", Files: 1, Bytes: 7},
		{Space: "other", Path: "a/b/c", Files: 1, Bytes: 8},
		{Space: "s", Path: "Drive", Files: 1, Bytes: 10},
		{Space: "s", Path: "Drive/A", Files: 1, Bytes: 20, Duplicates: 1},
		{Space: "s", Path: "Drive/A/B/C", Files: 2, Bytes: 3, Duplicates: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tree:\n got %+v\nwant %+v", got, want)
	}
	if tl.treeTruncated {
		t.Error("the tree was marked truncated")
	}
}

func TestTreeIsCapped(t *testing.T) {
	tl := newTally()
	tl.addTree("s", "", "", 1, false) // the root is listed first: files that do not fit fold into it
	for i := 0; i < maxTreeNodes+100; i++ {
		tl.addTree("s", "", fmt.Sprintf("dir%04d", i), 1, false)
	}
	if len(tl.tree) != maxTreeNodes || !tl.treeTruncated {
		t.Fatalf("%d nodes, truncated = %v", len(tl.tree), tl.treeTruncated)
	}
	files := 0
	for _, n := range tl.treeNodes() {
		files += n.Files
	}
	if files != maxTreeNodes+101 {
		t.Errorf("%d files counted, want %d (folded into the root)", files, maxTreeNodes+101)
	}
	// A listed folder keeps counting after the cap.
	tl.addTree("s", "", "dir0000", 1, false)
	if n := tl.tree[treeKey{"s", "dir0000"}]; n.Files != 2 {
		t.Errorf("dir0000 has %d files", n.Files)
	}
}

func TestSimulationReportsTheTree(t *testing.T) {
	e := newTestEnv(t)
	parts := takeoutParts(e)
	r := e.run(folderReq(parts, photoRules(), true)).Report
	if r.TreeTruncated {
		t.Error("truncated")
	}
	check := func(space, path string, files, dups int) {
		t.Helper()
		n := nodeOf(r.Tree, space, path)
		if n == nil || n.Files != files || n.Duplicates != dups || n.SpaceName != "space-"+space {
			t.Errorf("node %s:%q = %+v, want %d files and %d duplicates (tree %+v)", space, path, n, files, dups, r.Tree)
		}
	}
	check("p", "Photos/Google/Photos from 2020", 3, 0)
	check("p", "Photos/Google/Trip", 2, 1)
	check("d", "Drive", 1, 0)
	check("d", "Drive/Docs", 1, 0)
	check("d", "Drive/Docs/sub", 1, 0)
	if len(r.Tree) != 5 {
		t.Errorf("tree = %+v", r.Tree)
	}
	if n := nodeOf(r.Tree, "d", "Drive/Docs/sub"); n != nil && n.Bytes != 500 {
		t.Errorf("bytes = %d", n.Bytes)
	}
	// A real import does not build a preview.
	if real := e.run(folderReq(parts, photoRules(), false)).Report; len(real.Tree) != 0 {
		t.Errorf("a real import has a tree: %+v", real.Tree)
	}
}

// TestURLArchiveIsDownloadedOnce runs two simulations and the real import on the same address: the download is
// cached by address, so the server sends the archive once. Requests are counted per method and the bytes of the
// archive body that were served are summed.
func TestURLArchiveIsDownloadedOnce(t *testing.T) {
	data := zipBytes(t, map[string][]byte{
		"Takeout/Drive/a.txt":     []byte("alpha"),
		"Takeout/Drive/b/c.bin":   randomBytes(2000),
		"Takeout/Drive/b/d/e.bin": randomBytes(3000),
	})
	var gets, ranged atomic.Int64
	var served atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets.Add(1)
			if r.Header.Get("Range") != "" {
				ranged.Add(1)
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Content-Disposition", `attachment; filename="takeout-001.zip"`)
		n, _ := w.Write(data)
		served.Add(int64(n))
	}))
	defer srv.Close()

	e := newTestEnv(t, func(c *Config) { c.AllowHTTP, c.Policy = true, allowAll })
	req := func(folder string, dry bool) Request {
		return Request{
			Source: SourceSpec{Kind: domain.ImportModeURL, URLs: []string{srv.URL + "/takeout.zip"}},
			Rules:  Rules{DriveSpace: "d", DriveFolder: folder}, DryRun: dry,
		}
	}
	first := e.run(req("One", true))
	second := e.run(req("Two", true))
	real := e.run(req("Two", false))
	for _, v := range []JobView{first, second, real} {
		if v.Job.Status != domain.ImportDone || v.Report.Imported != 3 {
			t.Fatalf("job = %+v report = %+v", v.Job, v.Report)
		}
	}
	if nodeOf(first.Report.Tree, "d", "One/b/d") == nil || nodeOf(second.Report.Tree, "d", "Two/b/d") == nil {
		t.Errorf("trees: %+v and %+v", first.Report.Tree, second.Report.Tree)
	}
	if g := gets.Load(); g != 1 || ranged.Load() != 0 {
		t.Errorf("the archive was requested %d times (%d with a Range), want once", g, ranged.Load())
	}
	if s := served.Load(); s != int64(len(data)) {
		t.Errorf("%d bytes of the archive were served, want %d", s, len(data))
	}
	if got := e.spaces.paths("d"); len(got) != 3 {
		t.Errorf("stored files: %v", got)
	}
}
