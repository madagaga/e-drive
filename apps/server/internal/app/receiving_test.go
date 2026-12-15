package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
	"e-drive/internal/upload"
)

func TestReceivingFolderSettingValidation(t *testing.T) {
	ctx := context.Background()
	ro := new(atomic.Bool) // makes the disk of hd2 read-only
	core, s1, root1, s2, _ := twoSpaces(t, WithDrivers(func(s domain.Space) (storage.Driver, error) {
		d, err := local.Factory(s)
		if err != nil {
			return nil, err
		}
		if s.Name == "hd2" {
			return roDriver{Driver: d.(*local.Driver), ro: ro}, nil
		}
		return d, nil
	}))
	set := func(cfg space.ReceivingConfig) (space.ReceivingInfo, error) {
		return core.Spaces.SetReceivingFolder(ctx, cfg)
	}

	// Off by default, with a proposal.
	info, err := core.Spaces.ReceivingFolder(ctx)
	if err != nil || info.Enabled || info.Proposed == nil {
		t.Fatalf("initial info = %+v, %v", info, err)
	}

	// A space is required, and it must exist.
	if _, err := set(space.ReceivingConfig{Enabled: true, Path: "x"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("no space: %v", err)
	}
	if _, err := set(space.ReceivingConfig{Enabled: true, SpaceID: "nope", Path: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown space: %v", err)
	}
	// The path must be sane, and not the vault.
	for _, p := range []string{"../x", ".vault", "a/.vault/b"} {
		if _, err := set(space.ReceivingConfig{Enabled: true, SpaceID: s1.ID, Path: p}); !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("path %q: %v", p, err)
		}
	}
	// A file in the way.
	if _, err := set(space.ReceivingConfig{Enabled: true, SpaceID: s1.ID, Path: "f1.txt"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("file in the way: %v", err)
	}
	// An offline space, a read-only one.
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if _, err := set(space.ReceivingConfig{Enabled: true, SpaceID: s2.ID, Path: ""}); !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("offline space: %v", err)
	}
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceActive); err != nil {
		t.Fatal(err)
	}
	ro.Store(true)
	if _, err := set(space.ReceivingConfig{Enabled: true, SpaceID: s2.ID, Path: ""}); !errors.Is(err, domain.ErrReadOnly) {
		t.Fatalf("read-only space: %v", err)
	}
	if info, _ := core.Spaces.ReceivingFolder(ctx); info.Enabled || info.Proposed == nil || info.Proposed.ID == s2.ID {
		t.Fatalf("a read-only space must not be proposed: %+v", info)
	}
	ro.Store(false)

	// A missing folder is created, nested ones too; an existing one is kept.
	info, err = set(space.ReceivingConfig{Enabled: true, SpaceID: s1.ID, Path: "/Inbox/Phone/", IncludeSubfolders: true})
	if err != nil || !info.Enabled || info.Path != "Inbox/Phone" || info.SpaceName != "hd1" || !info.IncludeSubfolders || info.Problem != "" {
		t.Fatalf("enable: %+v, %v", info, err)
	}
	if st, err := os.Stat(filepath.Join(root1, "Inbox", "Phone")); err != nil || !st.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
	// The root of a dedicated space is accepted.
	if info, err = set(space.ReceivingConfig{Enabled: true, SpaceID: s2.ID, Path: ""}); err != nil || info.Path != "" || info.SpaceID != s2.ID {
		t.Fatalf("root of a space: %+v, %v", info, err)
	}
	// Survives a restart of the service: it is stored.
	if again, err := core.Spaces.ReceivingFolder(ctx); err != nil || !again.Enabled || again.SpaceID != s2.ID {
		t.Fatalf("stored setting: %+v, %v", again, err)
	}
	// Disabling keeps the place and the files.
	if info, err = set(space.ReceivingConfig{Enabled: false}); err != nil || info.Enabled || info.SpaceID != s2.ID {
		t.Fatalf("disable: %+v, %v", info, err)
	}
	// While enabled, an offline space is reported.
	enableReceiving(t, core, s1.ID, "Inbox", false)
	if err := core.Store.SetSpaceStatus(ctx, s1.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if info, _ := core.Spaces.ReceivingFolder(ctx); info.Problem != space.ReceivingProblemOffline {
		t.Fatalf("offline problem: %+v", info)
	}
}

func TestReceivingTarget(t *testing.T) {
	ctx := context.Background()
	core, s1, root1, _, _ := twoSpaces(t)

	if _, _, err := core.Spaces.ReceivingTarget(ctx); !errors.Is(err, domain.ErrReceivingDisabled) || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("disabled: %v", err)
	}
	enableReceiving(t, core, s1.ID, toSort, false)
	id, folder, err := core.Spaces.ReceivingTarget(ctx)
	if err != nil || id != s1.ID || folder != toSort {
		t.Fatalf("target = %q %q %v", id, folder, err)
	}
	// A folder someone deleted is made again.
	if err := os.RemoveAll(filepath.Join(root1, toSort)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := core.Spaces.ReceivingTarget(ctx); err != nil || !exists(root1, toSort) {
		t.Fatalf("recreate: %v", err)
	}
	// An offline space refuses with a distinct error, which is also an offline error.
	if err := core.Store.SetSpaceStatus(ctx, s1.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if _, _, err := core.Spaces.ReceivingTarget(ctx); !errors.Is(err, domain.ErrReceivingOffline) || !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("offline: %v", err)
	}
}

// tusUpload sends data through the tus endpoint with the given metadata and returns the status of the creation
// (and of the upload when it was created) and the body of the refusal.
func receivingUpload(t *testing.T, c tusClient, data []byte, metadata string) (status int, body string, path string) {
	t.Helper()
	resp, err := c.do("POST", c.base+"/api/uploads/", map[string]string{
		"Upload-Length":   itoa(int64(len(data))),
		"Upload-Metadata": metadata,
	}, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		return resp.StatusCode, string(b), ""
	}
	r, err := c.patch(resp.Header.Get("Location"), 0, data)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	p, _ := url.PathUnescape(r.Header.Get(upload.PathHeader))
	return r.StatusCode, "", p
}

func TestUploadWithoutDestinationGoesToTheReceivingFolder(t *testing.T) {
	ctx := context.Background()
	e, core, srv := newUploadServer(t)
	s, root := seedSpace(t, e, core)
	if _, err := core.Spaces.Scan(ctx, s.ID, true); err != nil {
		t.Fatal(err)
	}
	c := tusClient{t: t, base: srv.URL}
	data := []byte("phone picture")

	// Disabled: the upload is refused with a clear code, nothing is written.
	status, body, _ := receivingUpload(t, c, data, meta("filename", "IMG_1.jpg"))
	if status != 409 || !strings.Contains(body, "ERR_RECEIVING_DISABLED") {
		t.Fatalf("disabled: %d %q", status, body)
	}

	// An explicit destination always works, with the feature on or off.
	status, _, p := receivingUpload(t, c, data, meta("space_id", s.ID, "parent_path", "/a", "filename", "IMG_0.jpg"))
	if status != 204 || p != "a/IMG_0.jpg" {
		t.Fatalf("explicit: %d %q", status, p)
	}
	// Naming only half of a destination is an error.
	if status, _, _ := receivingUpload(t, c, data, meta("space_id", s.ID, "filename", "IMG_9.jpg")); status != 400 {
		t.Fatalf("half a destination: %d", status)
	}

	enableReceiving(t, core, s.ID, toSort, false)
	status, _, p = receivingUpload(t, c, data, meta("filename", "IMG_1.jpg"))
	if status != 204 || p != toSort+"/IMG_1.jpg" {
		t.Fatalf("receiving: %d %q", status, p)
	}
	got, err := os.ReadFile(filepath.Join(root, toSort, "IMG_1.jpg"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("content: %q %v", got, err)
	}
	if names := inboxNames(t, core); len(names) != 1 || names[0] != "IMG_1.jpg" {
		t.Fatalf("inbox = %v", names)
	}

	// The space of the folder is offline: refused with its own code, so the phone keeps the file and retries.
	if err := core.Store.SetSpaceStatus(ctx, s.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	status, body, _ = receivingUpload(t, c, data, meta("filename", "IMG_2.jpg"))
	if status != 409 || !strings.Contains(body, "ERR_RECEIVING_OFFLINE") {
		t.Fatalf("offline: %d %q", status, body)
	}
}
