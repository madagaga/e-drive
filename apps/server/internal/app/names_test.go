package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"
	"os"
	"strings"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/upload"
)

// Names are built from code points so that this file stays pure ASCII.
var (
	acute = string(rune(0x301))
	nfd   = "e" + acute + "te" + acute + ".txt" // "ete.txt" with combining accents
	nfc   = string(rune(0xe9)) + "t" + string(rune(0xe9)) + ".txt"
	cafe  = "caf" + string(rune(0xe9)) // NFC
)

func diskNames(t *testing.T, root string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, en := range entries {
		out[en.Name()] = true
	}
	return out
}

// tusUpload uploads data through the tus endpoint; it returns the status of
// the creation request and, when it succeeded, of the final PATCH.
func tusUpload(t *testing.T, c tusClient, data []byte, metadata string) (createStatus, patchStatus int) {
	t.Helper()
	resp, loc := c.create(len(data), metadata)
	if resp.StatusCode != 201 {
		return resp.StatusCode, 0
	}
	pr, err := c.patch(loc, 0, data)
	if err != nil {
		t.Fatal(err)
	}
	pr.Body.Close()
	return resp.StatusCode, pr.StatusCode
}

func TestUploadNamesAreNFC(t *testing.T) {
	e, core, srv := newUploadServer(t)
	sp, root := seedSpace(t, e, core)
	c := tusClient{t: t, base: srv.URL}

	cs, ps := tusUpload(t, c, []byte("hello"), meta("space_id", sp.ID, "parent_path", "/", "filename", nfd))
	if cs != 201 || ps != 204 {
		t.Fatalf("upload: %d %d", cs, ps)
	}
	names := diskNames(t, root)
	if !names[nfc] || names[nfd] {
		t.Fatalf("uploaded name must be stored as NFC, disk has %v", names)
	}
	if _, ok := nodeAt(t, core, sp.ID, nfc); !ok {
		t.Fatal("the NFC name is not indexed")
	}

	// New folders too.
	resp := postJSON(t, srv.URL+"/api/spaces/"+sp.ID+"/folders", `{"parent_path":"/","name":"cafe`+acute+`"}`)
	if resp.status != 201 || !strings.Contains(resp.body, `"name":"`+cafe+`"`) {
		t.Fatalf("mkdir: %d %s", resp.status, resp.body)
	}
	if !diskNames(t, root)[cafe] {
		t.Fatalf("folder not stored as NFC: %v", diskNames(t, root))
	}
}

func TestExternalNamesAreIndexedAsOnDisk(t *testing.T) {
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	sp, root := seedSpace(t, e, core)
	if err := os.WriteFile(osPath(root, nfd), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	onDisk := diskNames(t, root)
	if _, err := core.Spaces.Scan(context.Background(), sp.ID, false); err != nil {
		t.Fatal(err)
	}
	for name := range onDisk {
		if name == nfd || name == nfc {
			if _, ok := nodeAt(t, core, sp.ID, name); !ok {
				t.Fatalf("%q is on disk but not indexed under that exact name", name)
			}
		}
	}
	if n, _ := core.Spaces.ListNodes(context.Background(), sp.ID, ""); len(n) != 11+1 {
		t.Fatalf("unexpected index size %d", len(n))
	}
}

func TestCaseCollisions(t *testing.T) {
	ctx := context.Background()
	e, core, srv := newUploadServer(t)
	sp, root := seedSpace(t, e, core)
	writeFile(t, root, "Report.txt", "original")
	writeFile(t, root, "Docs/readme.md", "r")
	c := tusClient{t: t, base: srv.URL}
	base := srv.URL + "/api/spaces/" + sp.ID

	// Upload: refused before any data is sent, then accepted with the flag.
	resp, _ := c.create(3, meta("space_id", sp.ID, "parent_path", "/", "filename", "report.txt"))
	if resp.StatusCode != 409 {
		t.Fatalf("colliding upload: %d", resp.StatusCode)
	}
	if err := core.Spaces.ValidateUpload(ctx, sp.ID, "/", "REPORT.TXT", false); !errors.Is(err, domain.ErrCaseCollision) {
		t.Fatalf("ValidateUpload: %v", err)
	}
	cs, ps := tusUpload(t, c, []byte("abc"), meta("space_id", sp.ID, "parent_path", "/", "filename", "report.txt",
		upload.MetaAllowCaseCollision, "true"))
	if cs != 201 || ps != 204 {
		t.Fatalf("upload with allow_case_collision: %d %d", cs, ps)
	}
	if got, _ := os.ReadFile(osPath(root, "Report.txt")); string(got) != "original" {
		t.Fatalf("the existing file was overwritten: %q", got)
	}
	// The identical name is the usual " (1)" suffix rule, not a case collision.
	// On a case-sensitive file system the upload above created a distinct
	// "report.txt", which would now collide by case: remove it first.
	if diskNames(t, root)["report.txt"] {
		if err := os.Remove(osPath(root, "report.txt")); err != nil {
			t.Fatal(err)
		}
	}
	cs, ps = tusUpload(t, c, []byte("abc"), meta("space_id", sp.ID, "parent_path", "/", "filename", "Report.txt"))
	if cs != 201 || ps != 204 {
		t.Fatalf("same-name upload: %d %d", cs, ps)
	}
	suffixed := false
	for name := range diskNames(t, root) {
		suffixed = suffixed || strings.HasPrefix(name, "Report (")
	}
	if !suffixed {
		t.Fatalf("same name must be suffixed: %v", diskNames(t, root))
	}

	// Folders: 409 with a typed code.
	r := postJSON(t, base+"/folders", `{"parent_path":"/","name":"docs"}`)
	if r.status != 409 || !strings.Contains(r.body, `"code":"case_collision"`) {
		t.Fatalf("colliding mkdir: %d %s", r.status, r.body)
	}
	var j struct{ Error, Code string }
	_ = json.Unmarshal([]byte(r.body), &j)
	if !strings.Contains(j.Error, "Docs") {
		t.Fatalf("the error should name the existing entry: %q", j.Error)
	}
	r = postJSON(t, base+"/folders", `{"parent_path":"/","name":"docs","allow_case_collision":true}`)
	// 409 without the case_collision code is legitimate on a case-insensitive
	// filesystem (Windows, macOS): the folder really exists there.
	if strings.Contains(r.body, "case_collision") || (r.status != 201 && r.status != 409) {
		t.Fatalf("mkdir with the flag: %d %s", r.status, r.body)
	}
	r = postJSON(t, base+"/folders", `{"parent_path":"/","name":"fresh"}`)
	if r.status != 201 {
		t.Fatalf("plain mkdir: %d %s", r.status, r.body)
	}
	if r = postJSON(t, base+"/folders", `{"parent_path":"/","name":"fresh"}`); r.status != 409 || strings.Contains(r.body, "case_collision") {
		t.Fatalf("duplicate mkdir: %d %s", r.status, r.body)
	}
}

type httpResult struct {
	status int
	body   string
}

func postJSON(t *testing.T, url, body string) httpResult {
	t.Helper()
	resp, err := nethttp.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return httpResult{resp.StatusCode, string(b)}
}
