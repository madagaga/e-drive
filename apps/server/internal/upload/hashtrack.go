package upload

import (
	"io"
	nethttp "net/http"
	"path"
	"strconv"
	"sync"
	"time"

	"lukechampine.com/blake3"
)

const (
	// hashStateTTL is how long the hash of an upload that makes no progress is kept.
	hashStateTTL = time.Hour
	// maxHashStates bounds the uploads hashed at the same time; the others are hashed later by the background worker.
	maxHashStates = 256
)

// hashTracker computes the BLAKE3 hash of an upload while its bytes arrive: the body of every PATCH goes through a
// tee into the hasher of the upload, so the file is never read a second time. It sees the request, not tusd's
// storage, and only trusts what tusd confirmed: the hasher advances only when a PATCH starts at the offset the
// hasher is at and ends with 204 and the offset tusd reports. Anything else (a chunk that failed, a resume after a
// restart, two concurrent PATCH, an upload created with data in the POST) drops the hasher; the file then simply
// gets its hash from the background worker once it is in its space.
type hashTracker struct {
	mu     sync.Mutex
	states map[string]*hashState
}

type hashState struct {
	h         *blake3.Hasher
	committed int64 // bytes of the PATCH requests tusd answered 204 to
	pending   int64 // bytes of the PATCH in flight, read from its body
	busy      bool
	touched   time.Time
}

func newHashTracker() *hashTracker { return &hashTracker{states: map[string]*hashState{}} }

// wrap returns the handler h with the tracking of the PATCH requests.
func (t *hashTracker) wrap(h nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		id := path.Base(r.URL.Path)
		if r.Method != nethttp.MethodPatch || id == "." || id == "/" || r.Body == nil {
			h.ServeHTTP(w, r)
			return
		}
		offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if err != nil || offset < 0 {
			h.ServeHTTP(w, r)
			return
		}
		st := t.begin(id, offset)
		if st == nil {
			h.ServeHTTP(w, r)
			return
		}
		r.Body = &teeBody{ReadCloser: r.Body, st: st, mu: &t.mu}
		sw := &patchWriter{ResponseWriter: w}
		defer func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			st.busy = false
			end, perr := strconv.ParseInt(sw.Header().Get("Upload-Offset"), 10, 64)
			if sw.status == nethttp.StatusNoContent && perr == nil && end == offset+st.pending {
				st.committed, st.touched = end, time.Now()
				st.pending = 0
				return
			}
			delete(t.states, id)
		}()
		h.ServeHTTP(sw, r)
	})
}

// begin returns the state a PATCH at offset continues, or nil when the upload cannot be hashed (and forgets it).
func (t *hashTracker) begin(id string, offset int64) *hashState {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.states[id]
	if offset == 0 && st == nil {
		now := time.Now()
		for k, s := range t.states { // forget what stalled
			if now.Sub(s.touched) > hashStateTTL && !s.busy {
				delete(t.states, k)
			}
		}
		if len(t.states) >= maxHashStates {
			return nil
		}
		st = &hashState{h: blake3.New(32, nil), touched: now}
		t.states[id] = st
	}
	if st == nil {
		return nil
	}
	if st.busy || st.committed != offset {
		delete(t.states, id)
		return nil
	}
	st.busy, st.pending = true, 0
	return st
}

// take returns the hash of the completed upload, when every byte of it went through the hasher. It runs inside the
// final PATCH, before its response (see finish), and forgets the upload.
func (t *hashTracker) take(id string, size int64) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.states[id]
	delete(t.states, id)
	if st == nil || !st.busy || st.committed+st.pending != size {
		return nil
	}
	return st.h.Sum(nil)
}

type teeBody struct {
	io.ReadCloser
	st *hashState
	mu *sync.Mutex
}

func (b *teeBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		// Only this PATCH touches the hasher (busy), so no lock is needed around the write itself.
		_, _ = b.st.h.Write(p[:n])
		b.mu.Lock()
		b.st.pending += int64(n)
		b.mu.Unlock()
	}
	return n, err
}

// patchWriter records the status of the response.
type patchWriter struct {
	nethttp.ResponseWriter
	status int
}

func (w *patchWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *patchWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = nethttp.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the real writer.
func (w *patchWriter) Unwrap() nethttp.ResponseWriter { return w.ResponseWriter }
