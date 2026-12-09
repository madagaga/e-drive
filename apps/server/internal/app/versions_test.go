package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	nethttp "net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

// ingestFile uploads content as parent/name the way the tus endpoint does.
func ingestFile(t *testing.T, core *Core, spaceID, parent, name, content, onConflict string) (space.IngestResult, error) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "upload.tmp")
	if err := os.WriteFile(src, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return core.Spaces.Ingest(context.Background(), space.IngestRequest{
		SpaceID: spaceID, ParentPath: parent, Filename: name, SrcPath: src, OnConflict: onConflict,
	})
}

func mustIngest(t *testing.T, core *Core, spaceID, parent, name, content, onConflict string) space.IngestResult {
	t.Helper()
	res, err := ingestFile(t, core, spaceID, parent, name, content, onConflict)
	if err != nil {
		t.Fatalf("ingest %s/%s (%s): %v", parent, name, onConflict, err)
	}
	return res
}

func readDisk(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(osPath(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func versionList(t *testing.T, core *Core, spaceID, nodeID string) []domain.FileVersion {
	t.Helper()
	vs, err := core.Spaces.ListVersions(context.Background(), spaceID, nodeID)
	if err != nil {
		t.Fatalf("ListVersions: %v", err)
	}
	return vs
}

func versionContent(t *testing.T, core *Core, spaceID, nodeID string, no int) string {
	t.Helper()
	fc, err := core.Spaces.OpenVersion(context.Background(), spaceID, nodeID, no)
	if err != nil {
		t.Fatalf("OpenVersion %d: %v", no, err)
	}
	defer fc.Content.Close()
	b, err := io.ReadAll(fc.Content)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func versionDir(e env, spaceID, nodeUUID string) string {
	return filepath.Join(e.state, "spaces-data", spaceID, "versions", nodeUUID)
}

func TestReplaceKeepsUUIDAndFavorite(t *testing.T) {
	ctx := context.Background()
	e, core, s, root := scanned(t)
	before := mustNode(t, core, s.ID, "f1.txt")
	if err := core.Spaces.SetFavorite(ctx, s.ID, before.UUID); err != nil {
		t.Fatal(err)
	}

	res := mustIngest(t, core, s.ID, "", "f1.txt", "brand new content", space.OnConflictReplace)
	if res.Path != "f1.txt" || res.Node.UUID != before.UUID {
		t.Fatalf("result: %+v (uuid before %s)", res, before.UUID)
	}
	if got := readDisk(t, root, "f1.txt"); got != "brand new content" {
		t.Fatalf("disk content = %q", got)
	}
	after := mustNode(t, core, s.ID, "f1.txt")
	if after.UUID != before.UUID || after.Size != int64(len("brand new content")) {
		t.Fatalf("node after replace: %+v", after)
	}
	l, err := core.Spaces.Browse(ctx, s.ID, "")
	if err != nil || !l.Favorites[before.UUID] {
		t.Fatalf("favourite lost: %v %v", l.Favorites, err)
	}
	if exists(root, "f1 (1).txt") {
		t.Fatal("replace created a renamed copy")
	}

	vs := versionList(t, core, s.ID, before.UUID)
	if len(vs) != 1 || vs[0].VersionNo != 1 || vs[0].Size != before.Size {
		t.Fatalf("versions: %+v", vs)
	}
	if got := versionContent(t, core, s.ID, before.UUID, 1); got != "content 1" {
		t.Fatalf("version content = %q", got)
	}
	blob := filepath.Join(versionDir(e, s.ID, before.UUID), "1", "f1.txt")
	if b, err := os.ReadFile(blob); err != nil || string(b) != "content 1" {
		t.Fatalf("blob %s: %q %v", blob, b, err)
	}

	// The default mode is unchanged: a taken name is suffixed.
	res = mustIngest(t, core, s.ID, "", "f1.txt", "other", "")
	if res.Path != "f1 (1).txt" {
		t.Fatalf("rename mode path = %q", res.Path)
	}
	if got := versionList(t, core, s.ID, before.UUID); len(got) != 1 {
		t.Fatalf("rename mode created a version: %+v", got)
	}
}

func TestReplaceOfUnindexedFileAndFreeName(t *testing.T) {
	_, core, s, root := scanned(t)
	writeFile(t, root, "fresh.txt", "on disk only") // not scanned yet
	res := mustIngest(t, core, s.ID, "", "fresh.txt", "second", space.OnConflictReplace)
	if res.Node.UUID == "" {
		t.Fatalf("no node: %+v", res)
	}
	if vs := versionList(t, core, s.ID, res.Node.UUID); len(vs) != 1 || vs[0].Size != int64(len("on disk only")) {
		t.Fatalf("versions: %+v", vs)
	}
	// A free name is simply created.
	res = mustIngest(t, core, s.ID, "a", "new.txt", "hello", space.OnConflictReplace)
	if res.Path != "a/new.txt" || readDisk(t, root, "a/new.txt") != "hello" {
		t.Fatalf("create via replace: %+v", res)
	}
	if vs := versionList(t, core, s.ID, res.Node.UUID); len(vs) != 0 {
		t.Fatalf("versions of a new file: %+v", vs)
	}
}

func TestReplaceFolderIsAConflict(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	if err := core.Spaces.ValidateUploadOnConflict(ctx, s.ID, "", "a", false, space.OnConflictReplace); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("validate: %v", err)
	}
	if err := core.Spaces.ValidateUploadOnConflict(ctx, s.ID, "", "a", false, space.OnConflictRename); err != nil {
		t.Fatalf("validate rename: %v", err)
	}
	if err := core.Spaces.ValidateUploadOnConflict(ctx, s.ID, "", "f1.txt", false, space.OnConflictReplace); err != nil {
		t.Fatalf("validate file: %v", err)
	}
	if err := core.Spaces.ValidateUploadOnConflict(ctx, s.ID, "", "x", false, "bogus"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("validate bogus mode: %v", err)
	}
	if _, err := ingestFile(t, core, s.ID, "", "a", "data", space.OnConflictReplace); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("ingest over folder: %v", err)
	}
	if !exists(root, "a/x.txt") {
		t.Fatal("folder damaged")
	}
}

func TestVersionRestoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	e, core, s, root := scanned(t)
	n := mustNode(t, core, s.ID, "f2.txt")
	mustIngest(t, core, s.ID, "", "f2.txt", "B", space.OnConflictReplace) // v1 = original
	mustIngest(t, core, s.ID, "", "f2.txt", "CC", space.OnConflictReplace)
	vs := versionList(t, core, s.ID, n.UUID)
	if len(vs) != 2 || vs[0].VersionNo != 2 || vs[1].VersionNo != 1 {
		t.Fatalf("versions (newest first): %+v", vs)
	}

	res, err := core.Spaces.RestoreVersion(ctx, s.ID, n.UUID, 1)
	if err != nil || res.Node.UUID != n.UUID || res.Path != "f2.txt" {
		t.Fatalf("restore: %+v %v", res, err)
	}
	if got := readDisk(t, root, "f2.txt"); got != "content 2" {
		t.Fatalf("current = %q", got)
	}
	if cur := mustNode(t, core, s.ID, "f2.txt"); cur.UUID != n.UUID || cur.Size != int64(len("content 2")) {
		t.Fatalf("node: %+v", cur)
	}
	vs = versionList(t, core, s.ID, n.UUID)
	if len(vs) != 2 || vs[0].VersionNo != 3 || vs[1].VersionNo != 2 {
		t.Fatalf("versions after restore: %+v", vs)
	}
	if got := versionContent(t, core, s.ID, n.UUID, 3); got != "CC" {
		t.Fatalf("v3 = %q", got)
	}
	if got := versionContent(t, core, s.ID, n.UUID, 2); got != "B" {
		t.Fatalf("v2 = %q", got)
	}
	if _, err := os.Stat(filepath.Join(versionDir(e, s.ID, n.UUID), "1")); !os.IsNotExist(err) {
		t.Fatalf("restored blob left behind: %v", err)
	}
	if _, err := core.Spaces.RestoreVersion(ctx, s.ID, n.UUID, 1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("restore of a gone version: %v", err)
	}

	// Delete a version.
	if err := core.Spaces.DeleteVersion(ctx, s.ID, n.UUID, 2); err != nil {
		t.Fatal(err)
	}
	if vs := versionList(t, core, s.ID, n.UUID); len(vs) != 1 || vs[0].VersionNo != 3 {
		t.Fatalf("after delete: %+v", vs)
	}
	if _, err := os.Stat(filepath.Join(versionDir(e, s.ID, n.UUID), "2")); !os.IsNotExist(err) {
		t.Fatalf("deleted blob left behind: %v", err)
	}
	if err := core.Spaces.DeleteVersion(ctx, s.ID, n.UUID, 2); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	// A folder has no versions.
	dir := mustNode(t, core, s.ID, "a")
	if _, err := core.Spaces.ListVersions(ctx, s.ID, dir.UUID); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("versions of a folder: %v", err)
	}
	if _, err := core.Spaces.ListVersions(ctx, s.ID, "no-such-uuid"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("versions of an unknown node: %v", err)
	}
}

func TestVersionRetentionCap(t *testing.T) {
	e, core, s, root := scanned(t)
	n := mustNode(t, core, s.ID, "f3.txt")
	const replaces = domain.MaxVersionsPerFile + 3
	for i := 1; i <= replaces; i++ {
		mustIngest(t, core, s.ID, "", "f3.txt", fmt.Sprintf("rev %02d", i), space.OnConflictReplace)
	}
	vs := versionList(t, core, s.ID, n.UUID)
	if len(vs) != domain.MaxVersionsPerFile {
		t.Fatalf("kept %d versions, want %d", len(vs), domain.MaxVersionsPerFile)
	}
	if vs[0].VersionNo != replaces || vs[len(vs)-1].VersionNo != replaces-domain.MaxVersionsPerFile+1 {
		t.Fatalf("kept version numbers: %+v", vs)
	}
	// The oldest content (the original file) is gone with its blob.
	for no := 1; no <= replaces-domain.MaxVersionsPerFile; no++ {
		if _, err := os.Stat(filepath.Join(versionDir(e, s.ID, n.UUID), fmt.Sprint(no))); !os.IsNotExist(err) {
			t.Fatalf("blob of dropped version %d left: %v", no, err)
		}
	}
	if got := versionContent(t, core, s.ID, n.UUID, replaces); got != fmt.Sprintf("rev %02d", replaces-1) {
		t.Fatalf("newest version = %q", got)
	}
	if got := readDisk(t, root, "f3.txt"); got != fmt.Sprintf("rev %02d", replaces) {
		t.Fatalf("current = %q", got)
	}
}

func TestVersionsFollowTheTrash(t *testing.T) {
	ctx := context.Background()
	e, core, s, root := scanned(t)
	n := mustNode(t, core, s.ID, "f4.txt")
	mustIngest(t, core, s.ID, "", "f4.txt", "v2", space.OnConflictReplace)
	vdir := versionDir(e, s.ID, n.UUID)

	it, err := core.Spaces.Trash(ctx, s.ID, "f4.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(vdir, "1", "f4.txt")); err != nil {
		t.Fatalf("versions must stay while the file is trashed: %v", err)
	}
	if _, err := core.Spaces.ListVersions(ctx, s.ID, n.UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("versions of a trashed node: %v", err)
	}

	// Restoring gives the uuid back, and the versions with it.
	if _, err := core.Spaces.Restore(ctx, s.ID, it.ID); err != nil {
		t.Fatal(err)
	}
	if vs := versionList(t, core, s.ID, n.UUID); len(vs) != 1 {
		t.Fatalf("versions after restore: %+v", vs)
	}
	if !exists(root, "f4.txt") {
		t.Fatal("file not restored")
	}

	// Purging the trash item deletes the versions.
	it, err = core.Spaces.Trash(ctx, s.ID, "f4.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.PurgeTrashItem(ctx, s.ID, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vdir); !os.IsNotExist(err) {
		t.Fatalf("versions left after purge: %v", err)
	}
}

func TestVersionsOfPurgedFolderAreSwept(t *testing.T) {
	ctx := context.Background()
	e, core, s, _ := scanned(t)
	x := mustNode(t, core, s.ID, "a/x.txt")
	mustIngest(t, core, s.ID, "a", "x.txt", "xx", space.OnConflictReplace)
	vdir := versionDir(e, s.ID, x.UUID)
	it, err := core.Spaces.Trash(ctx, s.ID, "a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vdir); err != nil {
		t.Fatalf("versions must stay while the folder is trashed: %v", err)
	}
	if err := core.Spaces.PurgeTrashItem(ctx, s.ID, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vdir); !os.IsNotExist(err) {
		t.Fatalf("versions of the purged folder left: %v", err)
	}
}

func TestExpiredVersionsArePurged(t *testing.T) {
	ctx := context.Background()
	clk := newClock()
	e, core, s, _ := scanned(t, WithClock(clk.Now))
	a := mustNode(t, core, s.ID, "f5.txt")
	b := mustNode(t, core, s.ID, "f6.txt")
	mustIngest(t, core, s.ID, "", "f5.txt", "new5", space.OnConflictReplace)
	clk.Advance(60 * 24 * time.Hour)
	mustIngest(t, core, s.ID, "", "f6.txt", "new6", space.OnConflictReplace)
	clk.Advance(30*24*time.Hour - time.Minute) // f5's version: 90d - 1m
	if n, err := core.Spaces.PurgeExpiredVersions(ctx); err != nil || n != 0 {
		t.Fatalf("early purge: %d %v", n, err)
	}
	clk.Advance(time.Minute)
	if n, err := core.Spaces.PurgeExpiredVersions(ctx); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if vs := versionList(t, core, s.ID, a.UUID); len(vs) != 0 {
		t.Fatalf("expired version kept: %+v", vs)
	}
	if _, err := os.Stat(versionDir(e, s.ID, a.UUID)); !os.IsNotExist(err) {
		t.Fatalf("expired blob left: %v", err)
	}
	if vs := versionList(t, core, s.ID, b.UUID); len(vs) != 1 {
		t.Fatalf("young version lost: %+v", vs)
	}
}

func TestVersionsAreStableAcrossScans(t *testing.T) {
	ctx := context.Background()
	e, core, s, root := scanned(t)
	n := mustNode(t, core, s.ID, "f7.txt")
	mustIngest(t, core, s.ID, "", "f7.txt", "replaced", space.OnConflictReplace)

	st := mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true, Force: true})
	if st.Added != 0 || st.Removed != 0 || st.Missing != 0 || st.Moved != 0 {
		t.Fatalf("scan after replace: %+v", st)
	}
	if got := mustNode(t, core, s.ID, "f7.txt"); got.UUID != n.UUID {
		t.Fatalf("uuid changed by scan: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(e.state, "spaces-data")); err != nil {
		t.Fatal(err)
	}
	for _, line := range snapshot(t, core, s.ID) {
		if strings.Contains(line, "versions") {
			t.Fatalf("versions folder indexed: %q", line)
		}
	}

	// A change made outside e-drive is only updated by the scan: no version, same uuid.
	writeFile(t, root, "f7.txt", "changed outside, longer")
	bump(t, root, "f7.txt")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	got := mustNode(t, core, s.ID, "f7.txt")
	if got.UUID != n.UUID || got.Size != int64(len("changed outside, longer")) {
		t.Fatalf("node after external change: %+v", got)
	}
	if vs := versionList(t, core, s.ID, n.UUID); len(vs) != 1 {
		t.Fatalf("external change created a version: %+v", vs)
	}

	// Renaming keeps the versions attached (they follow the uuid).
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f7.txt", Name: sp("seven.txt")}); err != nil {
		t.Fatal(err)
	}
	if vs := versionList(t, core, s.ID, n.UUID); len(vs) != 1 {
		t.Fatalf("versions after rename: %+v", vs)
	}
}

func TestReplaceAcrossVolumesFallsBackToCopy(t *testing.T) {
	calls := 0
	e, core, s, root := scanned(t, WithTrashRename(func(oldpath, newpath string) error {
		calls++
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: space.ErrCrossDevice}
	}))
	n := mustNode(t, core, s.ID, "f8.txt")
	mustIngest(t, core, s.ID, "", "f8.txt", "after", space.OnConflictReplace)
	if calls == 0 {
		t.Fatal("the cross-volume path was not exercised")
	}
	if readDisk(t, root, "f8.txt") != "after" || versionContent(t, core, s.ID, n.UUID, 1) != "content 8" {
		t.Fatal("contents wrong after a cross-volume replace")
	}
	if _, err := os.Stat(filepath.Join(versionDir(e, s.ID, n.UUID), "1", "f8.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceFailureKeepsTheOriginal(t *testing.T) {
	_, core, s, root := scanned(t, WithTrashRename(func(string, string) error { return errors.New("disk on fire") }))
	n := mustNode(t, core, s.ID, "f9.txt")
	if _, err := ingestFile(t, core, s.ID, "", "f9.txt", "after", space.OnConflictReplace); err == nil {
		t.Fatal("expected an error")
	}
	if readDisk(t, root, "f9.txt") != "content 9" {
		t.Fatal("original lost")
	}
	if vs := versionList(t, core, s.ID, n.UUID); len(vs) != 0 {
		t.Fatalf("version recorded for a failed replace: %+v", vs)
	}
}

func TestVersionsHTTPAndTusReplace(t *testing.T) {
	e, core, srv := newUploadServer(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	n := mustNode(t, core, sp.ID, "f1.txt")
	c := tusClient{t: t, base: srv.URL}

	// tus upload with on_conflict=replace.
	body := []byte("uploaded through tus")
	resp, loc := c.create(len(body), meta("space_id", sp.ID, "parent_path", "/", "filename", "f1.txt", "on_conflict", "replace"))
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	pr, err := c.patch(loc, 0, body)
	if err != nil || pr.StatusCode != 204 {
		t.Fatalf("patch: %v %v", pr, err)
	}
	pr.Body.Close()
	if readDisk(t, root, "f1.txt") != string(body) {
		t.Fatal("not replaced")
	}
	// A folder cannot be replaced: refused at creation.
	if resp, _ := c.create(3, meta("space_id", sp.ID, "parent_path", "/", "filename", "a", "on_conflict", "replace")); resp.StatusCode != 409 {
		t.Fatalf("replace of a folder: %d", resp.StatusCode)
	}
	if resp, _ := c.create(3, meta("space_id", sp.ID, "parent_path", "/", "filename", "z", "on_conflict", "bogus")); resp.StatusCode != 400 {
		t.Fatalf("bogus on_conflict: %d", resp.StatusCode)
	}

	base := srv.URL + "/api/spaces/" + sp.ID + "/nodes/" + n.UUID + "/versions"
	do := func(method, url string) (*nethttp.Response, []byte) {
		req, _ := nethttp.NewRequest(method, url, nil)
		r, err := nethttp.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, b
	}

	r, b := do("GET", base)
	var list struct {
		Items []struct {
			VersionNo int    `json:"version_no"`
			Size      int64  `json:"size"`
			CreatedAt string `json:"created_at"`
		} `json:"items"`
	}
	if r.StatusCode != 200 || json.Unmarshal(b, &list) != nil || len(list.Items) != 1 || list.Items[0].VersionNo != 1 ||
		list.Items[0].Size != int64(len("content 1")) || list.Items[0].CreatedAt == "" {
		t.Fatalf("list: %d %s", r.StatusCode, b)
	}
	r, b = do("GET", base+"/1/content")
	if r.StatusCode != 200 || string(b) != "content 1" || !strings.HasPrefix(r.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %q %v", r.StatusCode, b, r.Header)
	}
	r, _ = do("GET", base+"/1/content?inline=1")
	if !strings.HasPrefix(r.Header.Get("Content-Disposition"), "inline") || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("inline headers: %v", r.Header)
	}
	if r, _ = do("GET", base+"/9/content"); r.StatusCode != 404 {
		t.Fatalf("unknown version: %d", r.StatusCode)
	}
	if r, _ = do("GET", base+"/abc/content"); r.StatusCode != 404 {
		t.Fatalf("malformed version: %d", r.StatusCode)
	}
	r, b = do("POST", base+"/1/restore")
	var node struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if r.StatusCode != 200 || json.Unmarshal(b, &node) != nil || node.ID != n.UUID || node.Path != "/f1.txt" {
		t.Fatalf("restore: %d %s", r.StatusCode, b)
	}
	if readDisk(t, root, "f1.txt") != "content 1" {
		t.Fatal("restore did not change the file")
	}
	if r, _ = do("DELETE", base+"/2"); r.StatusCode != 204 {
		t.Fatalf("delete: %d", r.StatusCode)
	}
	if r, _ = do("DELETE", base+"/2"); r.StatusCode != 404 {
		t.Fatalf("delete again: %d", r.StatusCode)
	}
	if r, _ = do("GET", srv.URL+"/api/spaces/"+sp.ID+"/nodes/nope/versions"); r.StatusCode != 404 {
		t.Fatalf("unknown node: %d", r.StatusCode)
	}
}
