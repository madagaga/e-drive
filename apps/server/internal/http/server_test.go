package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

type fakeStore struct {
	inst domain.Instance
	err  error
}

func (f fakeStore) Instance(context.Context) (domain.Instance, error) { return f.inst, f.err }

// fakeAuth accepts the session token "good"; other methods are not expected.
type fakeAuth struct{ AuthService }

func (fakeAuth) Authenticate(_ context.Context, token string) (domain.Session, error) {
	if token == "good" {
		return domain.Session{ID: "s1"}, nil
	}
	return domain.Session{}, domain.ErrUnauthenticated
}

func newTestHandler(st InstanceStore) nethttp.Handler {
	web := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		_, _ = io.WriteString(w, "spa")
	})
	return NewHandler(Deps{
		Version: "1.2.3",
		Store:   st,
		Auth:    fakeAuth{},
		Web:     web,
		Logger:  slog.New(slog.NewJSONHandler(io.Discard, nil)),
	})
}

func get(t *testing.T, h nethttp.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	rec := get(t, newTestHandler(fakeStore{}), "/healthz")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["status"] != "ok" {
		t.Fatalf("body = %q, err %v", rec.Body.String(), err)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("missing X-Request-Id")
	}
}

func TestVersion(t *testing.T) {
	h := newTestHandler(fakeStore{inst: domain.Instance{ID: "abc"}})
	rec := get(t, h, "/api/version")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["version"] != "1.2.3" || body["instance_id"] != "abc" {
		t.Fatalf("body = %v", body)
	}
}

func TestVersionStoreError(t *testing.T) {
	rec := get(t, newTestHandler(fakeStore{err: errors.New("boom")}), "/api/version")
	if rec.Code != 500 {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestLicenses(t *testing.T) {
	h := NewHandler(Deps{
		Store: fakeStore{}, Auth: fakeAuth{}, Licenses: "# Third-party notices\n",
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
	})
	if rec := get(t, h, "/api/licenses"); rec.Code != 401 {
		t.Fatalf("without a session: %d", rec.Code)
	}
	req := httptest.NewRequest(nethttp.MethodGet, "/api/licenses", nil)
	req.AddCookie(&nethttp.Cookie{Name: SessionCookie, Value: "good"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "# Third-party notices\n" ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("with a session: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestFallbackAndUnknownAPI(t *testing.T) {
	h := newTestHandler(fakeStore{})
	if rec := get(t, h, "/some/spa/route"); rec.Body.String() != "spa" {
		t.Fatalf("spa body = %q", rec.Body.String())
	}
	// Deny by default: an unknown /api route is 401 without a session, 404 with one.
	if rec := get(t, h, "/api/nope"); rec.Code != 401 {
		t.Fatalf("api unauthenticated: %d %q", rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest(nethttp.MethodGet, "/api/nope", nil)
	req.AddCookie(&nethttp.Cookie{Name: SessionCookie, Value: "good"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "not found") {
		t.Fatalf("api 404: %d %q", rec.Code, rec.Body.String())
	}
}

func TestRecoverer(t *testing.T) {
	h := chain(nethttp.HandlerFunc(func(nethttp.ResponseWriter, *nethttp.Request) { panic("x") }),
		requestID, recoverer(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	if rec := get(t, h, "/"); rec.Code != 500 {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestMiddlewareChainKeepsFlush(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	h := chain(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.WriteHeader(nethttp.StatusAccepted)
		if err := nethttp.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush through the chain: %v", err)
		}
		if _, ok := w.(nethttp.Flusher); !ok {
			t.Error("the wrapped writer is not an http.Flusher")
		}
	}), requestID, securityHeaders, accessLog(log), recoverer(log))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if !rec.Flushed {
		t.Error("the response was not flushed to the underlying writer")
	}
}
