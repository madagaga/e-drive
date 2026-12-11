package federation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/links"
)

// Errors of the recipient side.
var (
	// ErrRemoteGone: the issuer answered 403, the share was revoked, released or expired ("No longer available").
	ErrRemoteGone = errors.New("this share is no longer available")
	// ErrRemoteUnavailable: the issuer did not answer.
	ErrRemoteUnavailable = errors.New("the other e-drive is not reachable")
)

// RemoteError is an error answered by the issuer (other than 403).
type RemoteError struct {
	Status int
	Code   string
	Msg    string
	base   error
}

func (e *RemoteError) Error() string { return e.Msg }
func (e *RemoteError) Unwrap() error { return e.base }

const (
	callTimeout     = 30 * time.Second
	maxJSONResponse = 8 << 20
)

// Invite is what a pasted /p/<token> address contains.
type Invite struct {
	BaseURL string
	Token   string
}

// ParseLink reads an address pasted in the Import view. It is only an address: nothing is contacted.
func (s *Service) ParseLink(raw string) (Invite, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && s.cfg.AllowHTTP)) {
		return Invite{}, fmt.Errorf("a link of another e-drive must be an https address: %w", domain.ErrInvalid)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 2 || segs[len(segs)-2] != "p" || len(segs[len(segs)-1]) != links.TokenLen {
		return Invite{}, fmt.Errorf("this is not a share link (expected https://host/p/<token>): %w", domain.ErrInvalid)
	}
	prefix := strings.Join(segs[:len(segs)-2], "/")
	base := u.Scheme + "://" + u.Host
	if prefix != "" {
		base += "/" + prefix
	}
	return Invite{BaseURL: base, Token: segs[len(segs)-1]}, nil
}

func (s *Service) httpURL(base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && s.cfg.AllowHTTP)) {
		return fmt.Errorf("address %q: %w", base, domain.ErrInvalid)
	}
	return nil
}

func readJSON(resp *http.Response, v any) error {
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONResponse)).Decode(v); err != nil {
		return fmt.Errorf("decode answer: %w", err)
	}
	return nil
}

// statusError turns an error answer of the issuer into an error (the body is consumed and closed).
func statusError(resp *http.Response) error {
	defer resp.Body.Close()
	var body struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	if body.Error == "" {
		body.Error = http.StatusText(resp.StatusCode)
	}
	e := &RemoteError{Status: resp.StatusCode, Code: body.Code, Msg: body.Error}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		e.base = domain.ErrNotFound
	case resp.StatusCode == http.StatusConflict:
		e.base = domain.ErrConflict
	case resp.StatusCode == http.StatusBadRequest:
		e.base = domain.ErrInvalid
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusTooManyRequests:
		e.base = ErrRemoteUnavailable
	}
	return e
}

// fetchWellKnown reads the unsigned identity document of an instance.
func (s *Service) fetchWellKnown(ctx context.Context, base string) (WellKnown, error) {
	var wk WellKnown
	if err := s.httpURL(base); err != nil {
		return wk, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/.well-known/edrive", nil)
	if err != nil {
		return wk, fmt.Errorf("%w: %w", domain.ErrInvalid, err)
	}
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return wk, fmt.Errorf("%w: %w", ErrRemoteUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return wk, fmt.Errorf("%s does not look like an e-drive (HTTP %d): %w", base, resp.StatusCode, domain.ErrInvalid)
	}
	if err := readJSON(resp, &wk); err != nil {
		return wk, fmt.Errorf("%s does not look like an e-drive: %w", base, domain.ErrInvalid)
	}
	raw, err := base64.StdEncoding.DecodeString(wk.PublicKey)
	if wk.Protocol != ProtocolVersion || !validInstanceID(wk.InstanceID) || err != nil || len(raw) != 32 {
		return wk, fmt.Errorf("%s does not speak this sharing protocol: %w", base, domain.ErrInvalid)
	}
	return wk, nil
}

// sendSigned performs one signed call to another instance. jsonBody, when not nil, is the JSON document sent (and
// covered by the signature); otherwise body is streamed unsigned.
func (s *Service) sendSigned(ctx context.Context, method, target, audience string, hdr http.Header, jsonBody []byte, body io.Reader) (*http.Response, error) {
	var rd io.Reader = body
	if jsonBody != nil {
		rd = bytes.NewReader(jsonBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrInvalid, err)
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	if cl := hdr.Get("Content-Length"); cl != "" && jsonBody == nil {
		if n, err := strconv.ParseInt(cl, 10, 64); err == nil {
			req.ContentLength = n // a known length avoids chunked encoding (tus PATCH)
		}
	}
	if jsonBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err := s.signer.Sign(req, audience, jsonBody); err != nil {
		return nil, err
	}
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %w", ErrRemoteUnavailable, err)
	}
	return resp, nil
}

// AddRemote claims the share behind a pasted link and creates the remote disk. myBase is the public address of this
// instance (informational for the issuer).
func (s *Service) AddRemote(ctx context.Context, raw, myBase string) (domain.RemoteDisk, error) {
	if err := s.init(ctx); err != nil {
		return domain.RemoteDisk{}, err
	}
	inv, err := s.ParseLink(raw)
	if err != nil {
		return domain.RemoteDisk{}, err
	}
	wk, err := s.fetchWellKnown(ctx, inv.BaseURL)
	if err != nil {
		return domain.RemoteDisk{}, err
	}
	if wk.InstanceID == s.instance {
		return domain.RemoteDisk{}, fmt.Errorf("this link points to your own e-drive: %w", domain.ErrInvalid)
	}
	if _, err := s.cfg.Store.PinPeer(ctx, domain.Peer{InstanceID: wk.InstanceID, BaseURL: inv.BaseURL, PublicKey: wk.PublicKey, DisplayName: wk.Name}); err != nil {
		return domain.RemoteDisk{}, err
	}
	body, err := json.Marshal(ClaimRequest{
		Token: inv.Token, InstanceID: s.instance, InstanceURL: myBase,
		PublicKey: base64.StdEncoding.EncodeToString(s.pub), DisplayName: s.displayName(ctx),
	})
	if err != nil {
		return domain.RemoteDisk{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	resp, err := s.sendSigned(cctx, http.MethodPost, inv.BaseURL+"/fed/v1/claim", wk.InstanceID, nil, body, nil)
	if err != nil {
		return domain.RemoteDisk{}, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		serr := statusError(resp)
		var re *RemoteError
		if errors.As(serr, &re) && (re.Status == http.StatusNotFound || re.Status == http.StatusForbidden) {
			return domain.RemoteDisk{}, fmt.Errorf("this link is no longer valid or cannot be added to an e-drive: %w", domain.ErrLinkGone)
		}
		if errors.As(serr, &re) && re.Status == http.StatusConflict && re.Code == "key_mismatch" {
			return domain.RemoteDisk{}, domain.ErrKeyMismatch
		}
		return domain.RemoteDisk{}, serr
	}
	var cr ClaimResult
	if err := readJSON(resp, &cr); err != nil {
		return domain.RemoteDisk{}, err
	}
	if d, err := s.cfg.Store.RemoteDiskByGrant(ctx, wk.InstanceID, cr.GrantID); err == nil {
		return d, nil // a retry of a claim whose answer was lost
	}
	id, err := newID()
	if err != nil {
		return domain.RemoteDisk{}, err
	}
	now := s.now().UTC()
	d := domain.RemoteDisk{
		ID: id, IssuerID: wk.InstanceID, IssuerURL: inv.BaseURL, GrantID: cr.GrantID, Name: cr.Name, Kind: cr.Kind, Role: cr.Role,
		State: domain.RemoteActive, CreatedAt: now, LastOKAt: &now, IssuerName: wk.Name,
	}
	if err := s.cfg.Store.CreateRemoteDisk(ctx, d); err != nil {
		return domain.RemoteDisk{}, err
	}
	s.audit(ctx, audit.Event{Action: "remote.add", Details: map[string]any{"disk": id, "name": d.Name, "issuer": inv.BaseURL, "role": d.Role}})
	return d, nil
}

// ListRemote returns the remote disks.
func (s *Service) ListRemote(ctx context.Context) ([]domain.RemoteDisk, error) {
	return s.cfg.Store.ListRemoteDisks(ctx)
}

// GetRemote returns one remote disk.
func (s *Service) GetRemote(ctx context.Context, id string) (domain.RemoteDisk, error) {
	return s.cfg.Store.GetRemoteDisk(ctx, id)
}

// call sends a signed request about the grant of a remote disk. A 2xx answer is returned open; 403 marks the disk as
// gone; other failures are errors.
func (s *Service) call(ctx context.Context, d domain.RemoteDisk, method, rel string, q url.Values, hdr http.Header, jsonBody []byte, body io.Reader) (*http.Response, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	if d.State == domain.RemoteGone {
		return nil, ErrRemoteGone
	}
	target := d.IssuerURL + "/fed/v1/grants/" + url.PathEscape(d.GrantID) + rel
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	resp, err := s.sendSigned(ctx, method, target, d.IssuerID, hdr, jsonBody, body)
	if err != nil {
		s.noteRemote(ctx, d, nil, err)
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusForbidden:
		resp.Body.Close()
		if err := s.cfg.Store.SetRemoteState(ctx, d.ID, domain.RemoteGone, "", nil); err != nil {
			s.cfg.Log.Warn("cannot record that a share is gone", "disk", d.ID, "err", err)
		}
		return nil, ErrRemoteGone
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		s.noteRemote(ctx, d, resp, nil)
		return resp, nil
	}
	return nil, statusError(resp)
}

// noteRemote keeps the health of a remote disk: the last success, the last error. It writes at most once a minute.
func (s *Service) noteRemote(ctx context.Context, d domain.RemoteDisk, resp *http.Response, err error) {
	now := s.now()
	if v, ok := s.seen.Load(d.ID); ok && now.Sub(v.(time.Time)) < time.Minute && err == nil && d.LastError == "" {
		return
	}
	s.seen.Store(d.ID, now)
	msg := ""
	var ok *time.Time
	if err != nil {
		msg = err.Error()
		if len(msg) > 300 {
			msg = msg[:300]
		}
	} else {
		ok = &now
	}
	if e := s.cfg.Store.SetRemoteState(context.WithoutCancel(ctx), d.ID, domain.RemoteActive, msg, ok); e != nil {
		s.cfg.Log.Warn("cannot record the health of a remote disk", "disk", d.ID, "err", e)
	}
}

// RemoteList lists a folder (or describes a file) of a remote disk.
func (s *Service) RemoteList(ctx context.Context, d domain.RemoteDisk, rel string) (Listing, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	resp, err := s.call(ctx, d, http.MethodGet, "/list", url.Values{"path": {rel}}, nil, nil, nil)
	if err != nil {
		return Listing{}, err
	}
	var l Listing
	if err := readJSON(resp, &l); err != nil {
		return Listing{}, err
	}
	return l, nil
}

// RemoteContent opens the content of a file of a remote disk; the Range and If-Range headers are forwarded. The caller
// closes the body and relays the status and headers.
func (s *Service) RemoteContent(ctx context.Context, d domain.RemoteDisk, rel string, hdr http.Header) (*http.Response, error) {
	fwd := http.Header{}
	for _, k := range []string{"Range", "If-Range"} {
		if v := hdr.Get(k); v != "" {
			fwd.Set(k, v)
		}
	}
	return s.call(ctx, d, http.MethodGet, "/content", url.Values{"path": {rel}}, fwd, nil, nil)
}

// cacheDir is where the thumbnails of a remote disk are kept.
func (s *Service) cacheDir(diskID string) string {
	return filepath.Join(s.cfg.StateDir, "fed-cache", diskID)
}

// RemoteThumb returns the path of the cached thumbnail of a file, fetching it first when needed. version (the version
// of the entry) keys the cache so that a modified file gets a new thumbnail.
func (s *Service) RemoteThumb(ctx context.Context, d domain.RemoteDisk, rel, size, version string) (string, error) {
	sum := sha256.Sum256([]byte(rel + "|" + size + "|" + version))
	p := filepath.Join(s.cacheDir(d.ID), hex.EncodeToString(sum[:12])+".webp")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	var last error
	for attempt := 0; attempt < 4; attempt++ {
		cctx, cancel := context.WithTimeout(ctx, callTimeout)
		resp, err := s.call(cctx, d, http.MethodGet, "/thumb", url.Values{"path": {rel}, "size": {size}}, nil, nil, nil)
		if err != nil {
			cancel()
			var re *RemoteError
			if errors.As(err, &re) && re.Status == http.StatusServiceUnavailable { // not generated yet
				last = err
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(time.Second):
				}
				continue
			}
			return "", err
		}
		err = writeCache(p, resp.Body)
		resp.Body.Close()
		cancel()
		return p, err
	}
	return "", last
}

func writeCache(p string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(tmp, io.LimitReader(r, 64<<20))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// RemoteChanges long-polls the changes of the share.
func (s *Service) RemoteChanges(ctx context.Context, d domain.RemoteDisk, since string, wait time.Duration) (Changes, error) {
	ctx, cancel := context.WithTimeout(ctx, wait+callTimeout)
	defer cancel()
	q := url.Values{"since": {since}}
	if wait > 0 {
		q.Set("wait", fmt.Sprint(int(wait.Seconds())))
	}
	resp, err := s.call(ctx, d, http.MethodGet, "/changes", q, nil, nil, nil)
	if err != nil {
		return Changes{}, err
	}
	var c Changes
	if err := readJSON(resp, &c); err != nil {
		return Changes{}, err
	}
	return c, nil
}

func (s *Service) requireEditor(d domain.RemoteDisk) error {
	if d.Role != domain.RoleEditor {
		return fmt.Errorf("this share is read-only: %w", domain.ErrReadOnly)
	}
	return nil
}

func (s *Service) remoteJSON(ctx context.Context, d domain.RemoteDisk, method, rel string, q url.Values, hdr http.Header, in any) (Entry, error) {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return Entry{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	resp, err := s.call(ctx, d, method, rel, q, hdr, body, nil)
	if err != nil {
		return Entry{}, err
	}
	if resp.StatusCode == http.StatusNoContent {
		resp.Body.Close()
		return Entry{}, nil
	}
	var e Entry
	return e, readJSON(resp, &e)
}

// RemoteMkdir creates a folder in a remote disk (editor role).
func (s *Service) RemoteMkdir(ctx context.Context, d domain.RemoteDisk, parent, name string) (Entry, error) {
	if err := s.requireEditor(d); err != nil {
		return Entry{}, err
	}
	return s.remoteJSON(ctx, d, http.MethodPost, "/mkdir", nil, nil, map[string]string{"parent": parent, "name": name})
}

// RemoteRename renames an item of a remote disk (editor role); version is the version it was listed with.
func (s *Service) RemoteRename(ctx context.Context, d domain.RemoteDisk, rel, name, version string) (Entry, error) {
	if err := s.requireEditor(d); err != nil {
		return Entry{}, err
	}
	return s.remoteJSON(ctx, d, http.MethodPost, "/rename", nil, http.Header{"If-Match": {`"` + version + `"`}}, map[string]string{"path": rel, "name": name})
}

// RemoteDelete deletes an item of a remote disk (editor role); it goes to the trash of the issuer.
func (s *Service) RemoteDelete(ctx context.Context, d domain.RemoteDisk, rel, version string) error {
	if err := s.requireEditor(d); err != nil {
		return err
	}
	_, err := s.remoteJSON(ctx, d, http.MethodDelete, "/nodes", url.Values{"path": {rel}}, http.Header{"If-Match": {`"` + version + `"`}}, nil)
	return err
}

// RemoteUpload sends a file to a remote disk (editor role) with the tus protocol. The size must be known. There is no
// offline queue: an unreachable issuer fails the upload.
func (s *Service) RemoteUpload(ctx context.Context, d domain.RemoteDisk, parent, name string, size int64, body io.Reader) (string, error) {
	if err := s.requireEditor(d); err != nil {
		return "", err
	}
	meta := func(k, v string) string { return k + " " + base64.StdEncoding.EncodeToString([]byte(v)) }
	hdr := http.Header{
		"Tus-Resumable": {"1.0.0"}, "Upload-Length": {fmt.Sprint(size)},
		"Upload-Metadata": {strings.Join([]string{meta("space_id", d.GrantID), meta("parent_path", parent), meta("filename", name)}, ",")},
	}
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	resp, err := s.call(cctx, d, http.MethodPost, "/uploads/", nil, hdr, nil, nil)
	cancel()
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	id := loc[strings.LastIndex(loc, "/")+1:]
	if id == "" {
		return "", fmt.Errorf("the other e-drive gave no upload address: %w", ErrRemoteUnavailable)
	}
	phdr := http.Header{
		"Tus-Resumable": {"1.0.0"}, "Upload-Offset": {"0"}, "Content-Type": {"application/offset+octet-stream"},
		"Content-Length": {fmt.Sprint(size)},
	}
	if size == 0 {
		return name, nil // tus completes an empty upload at creation
	}
	presp, err := s.call(ctx, d, http.MethodPatch, "/uploads/"+url.PathEscape(id), nil, phdr, nil, io.LimitReader(body, size))
	if err != nil {
		return "", err
	}
	presp.Body.Close()
	p, _ := url.PathUnescape(presp.Header.Get("X-Edrive-Path"))
	return p, nil
}

// ---- Removing a remote disk -------------------------------------------------------------------------

// RemoveResult says how a removal went.
type RemoveResult struct {
	// Released is true when the issuer was told.
	Released bool `json:"released"`
	// Queued is true when the issuer could not be reached: the release is retried in the background.
	Queued bool `json:"queued"`
}

// outboxGiveUp is how long an undelivered release is retried.
const outboxGiveUp = 30 * 24 * time.Hour

// RemoveRemote removes a remote disk from this instance. An active share is released at the issuer first; one that is
// already gone is only removed locally; when the issuer does not answer the removal is immediate and the release is
// queued. The copies made with "Copy to my e-drive" are never touched.
func (s *Service) RemoveRemote(ctx context.Context, id string) (RemoveResult, error) {
	if err := s.init(ctx); err != nil {
		return RemoveResult{}, err
	}
	d, err := s.cfg.Store.GetRemoteDisk(ctx, id)
	if err != nil {
		return RemoveResult{}, err
	}
	var res RemoveResult
	var ob *domain.OutboxItem
	if d.State == domain.RemoteActive {
		switch err := s.sendRelease(ctx, d.IssuerURL, d.IssuerID, d.GrantID); {
		case err == nil:
			res.Released = true
		case errors.Is(err, ErrRemoteUnavailable):
			oid, ierr := newID()
			if ierr != nil {
				return res, ierr
			}
			now := s.now().UTC()
			ob = &domain.OutboxItem{ID: oid, IssuerID: d.IssuerID, IssuerURL: d.IssuerURL, GrantID: d.GrantID, CreatedAt: now, NextTryAt: now.Add(outboxDelay(0))}
			res.Queued = true
		default:
			return res, err
		}
	}
	if err := s.cfg.Store.DeleteRemoteDisk(ctx, id, ob); err != nil {
		return res, err
	}
	if err := os.RemoveAll(s.cacheDir(id)); err != nil {
		s.cfg.Log.Warn("cannot remove the cache of a remote disk", "disk", id, "err", err)
	}
	s.audit(ctx, audit.Event{Action: "remote.remove", Details: map[string]any{"disk": id, "name": d.Name, "released": res.Released, "queued": res.Queued}})
	return res, nil
}

// sendRelease sends DELETE /fed/v1/grants/{id}. A 403 or 404 means there is nothing left to release.
func (s *Service) sendRelease(ctx context.Context, issuerURL, issuerID, grantID string) error {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := s.sendSigned(cctx, http.MethodDelete, issuerURL+"/fed/v1/grants/"+url.PathEscape(grantID), issuerID, nil, nil, nil)
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound:
		resp.Body.Close()
		return nil
	}
	return statusError(resp)
}

// outboxDelay is the wait before the next try of a release: 10 minutes, doubling, at most a day.
func outboxDelay(attempts int) time.Duration {
	d := 10 * time.Minute
	for i := 0; i < attempts && d < 24*time.Hour; i++ {
		d *= 2
	}
	return min(d, 24*time.Hour)
}

// RunOutbox retries the releases that could not be delivered, and gives up on the ones older than 30 days.
func (s *Service) RunOutbox(ctx context.Context) error {
	if err := s.init(ctx); err != nil {
		return err
	}
	now := s.now()
	if n, err := s.cfg.Store.PurgeOutbox(ctx, now.Add(-outboxGiveUp)); err != nil {
		return err
	} else if n > 0 {
		s.cfg.Log.Info("gave up releasing shares of unreachable instances", "count", n)
	}
	items, err := s.cfg.Store.DueOutbox(ctx, now, 50)
	if err != nil {
		return err
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.sendRelease(ctx, it.IssuerURL, it.IssuerID, it.GrantID); err != nil {
			if rerr := s.cfg.Store.RescheduleOutbox(ctx, it.ID, now.Add(outboxDelay(it.Attempts+1))); rerr != nil {
				return rerr
			}
			continue
		}
		if err := s.cfg.Store.DeleteOutbox(ctx, it.ID); err != nil {
			return err
		}
	}
	return nil
}
