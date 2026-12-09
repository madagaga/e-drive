package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/update"
)

type fakeUpdates struct {
	status   update.Status
	applyErr error
	restarts int
	reverted bool
}

func (f *fakeUpdates) Status() update.Status       { return f.status }
func (f *fakeUpdates) Check(context.Context) error { return nil }
func (f *fakeUpdates) Revert() error               { f.reverted = true; return nil }
func (f *fakeUpdates) Restart()                    { f.restarts++ }
func (f *fakeUpdates) UpdateBinary(context.Context) (string, error) {
	return "1.2.0", f.applyErr
}

func updatesHandler(f *fakeUpdates) nethttp.Handler {
	return NewHandler(Deps{
		Version: "1.0.0", Store: fakeStore{}, Auth: fakeAuth{}, Update: f,
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
	})
}

func updatesReq(h nethttp.Handler, method, path string, session bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set(CSRFHeader, CSRFValue)
	if session {
		req.AddCookie(&nethttp.Cookie{Name: SessionCookie, Value: "good"})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUpdatesRequireSession(t *testing.T) {
	h := updatesHandler(&fakeUpdates{})
	for _, r := range [][2]string{{"GET", "/api/admin/updates"}, {"POST", "/api/admin/updates/check"},
		{"POST", "/api/admin/updates/binary"}, {"POST", "/api/admin/updates/binary/revert"}} {
		if rec := updatesReq(h, r[0], r[1], false); rec.Code != 401 {
			t.Errorf("%s %s without a session: %d", r[0], r[1], rec.Code)
		}
	}
}

func TestUpdatesStatus(t *testing.T) {
	now := time.Now()
	f := &fakeUpdates{status: update.Status{
		Binary: update.BinaryStatus{Current: "1.0.0", Latest: "1.2.0", Available: true, Reason: update.ReasonImageRequired},
		Image:  update.ImageStatus{Current: "1.0.0", LatestMin: "1.1.0", Required: true}, CheckedAt: &now,
	}}
	rec := updatesReq(updatesHandler(f), "GET", "/api/admin/updates", true)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	var body struct {
		Binary struct {
			Current, Latest, Reason string
			Available               bool
		}
		Image struct{ Required bool }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Binary.Current != "1.0.0" || body.Binary.Reason != "image update required" || !body.Image.Required {
		t.Fatalf("body %s", rec.Body.String())
	}
}

func TestUpdateBinaryAnswersThenRestarts(t *testing.T) {
	f := &fakeUpdates{}
	rec := updatesReq(updatesHandler(f), "POST", "/api/admin/updates/binary", true)
	if rec.Code != 202 || f.restarts != 1 {
		t.Fatalf("status %d restarts %d", rec.Code, f.restarts)
	}
}

func TestUpdateBinaryRefused(t *testing.T) {
	f := &fakeUpdates{applyErr: fmt.Errorf("image update required: %w", domain.ErrConflict)}
	rec := updatesReq(updatesHandler(f), "POST", "/api/admin/updates/binary", true)
	if rec.Code != 409 || f.restarts != 0 {
		t.Fatalf("status %d restarts %d", rec.Code, f.restarts)
	}
	f = &fakeUpdates{applyErr: fmt.Errorf("sha256 mismatch: %w", domain.ErrInvalid)}
	if rec := updatesReq(updatesHandler(f), "POST", "/api/admin/updates/binary", true); rec.Code != 422 || f.restarts != 0 {
		t.Fatalf("status %d", rec.Code)
	}
	f = &fakeUpdates{applyErr: fmt.Errorf("network down")}
	if rec := updatesReq(updatesHandler(f), "POST", "/api/admin/updates/binary", true); rec.Code != 502 {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRevertBinary(t *testing.T) {
	f := &fakeUpdates{}
	rec := updatesReq(updatesHandler(f), "POST", "/api/admin/updates/binary/revert", true)
	if rec.Code != 202 || !f.reverted || f.restarts != 1 {
		t.Fatalf("status %d reverted %v restarts %d", rec.Code, f.reverted, f.restarts)
	}
}
