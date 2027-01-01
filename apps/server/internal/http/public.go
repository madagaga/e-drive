package http

import (
	"bytes"
	_ "embed" // pages.html and public.css
	"errors"
	"fmt"
	"html/template"
	"math"
	nethttp "net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/auth"
	"e-drive/internal/domain"
	"e-drive/internal/links"
)

// The public pages are rendered by the server (no script, no inline style), so the strict CSP of the
// application applies to them unchanged and a visitor never loads the application itself.
//
//go:embed public/pages.html
var pagesHTML string

//go:embed public/public.css
var publicCSS []byte

// pageTemplates holds the pages in each language: their texts go through the function t.
var pageTemplates = func() map[pageLang]*template.Template {
	out := map[pageLang]*template.Template{}
	for _, l := range []pageLang{langEN, langFR} {
		funcs := template.FuncMap{"t": l.text, "lang": func() string { return string(l) }}
		out[l] = template.Must(template.New("pages").Funcs(funcs).Parse(pagesHTML))
	}
	return out
}()

// linkCookie carries the proof that a visitor entered the password of a link. It is scoped to /p/<token>,
// so a cookie obtained for one link is never sent to another.
const linkCookie = "edrive_link"

func (d Deps) registerPublic(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /p/{token}", d.publicPage)
	mux.HandleFunc("POST /p/{token}/unlock", d.publicUnlock)
	mux.HandleFunc("GET /p/{token}/content", d.publicContent)
	mux.HandleFunc("GET /p/{token}/thumb", d.publicThumb)
	mux.HandleFunc("GET /pub-static/public.css", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(publicCSS)
	})
}

type crumb struct{ Name, URL string }

type entryView struct {
	Name, Size, Modified string
	IsDir                bool
	Open, Download       string
	Thumb                string
}

type previewView struct{ Kind, Name, Inline, ThumbLarge string }

type pubPage struct {
	Title, Base, Error    string
	Name, Size, Modified  string
	Back, Download, Quota string
	Preview               *previewView
	Crumbs                []crumb
	Entries               []entryView
}

// render writes a page. Public pages are never cached: they follow the state of the link.
func (d Deps) render(w nethttp.ResponseWriter, r *nethttp.Request, status int, name string, p pubPage) {
	var buf bytes.Buffer
	if err := pageTemplates[visitorLang(r)].ExecuteTemplate(&buf, name, p); err != nil {
		d.Logger.ErrorContext(r.Context(), "render public page", "page", name, "err", err, "request_id", RequestID(r.Context()))
		nethttp.Error(w, "internal error", nethttp.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Add("Vary", "Accept-Language")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func visitorLang(r *nethttp.Request) pageLang { return pageLangOf(r.Header.Get("Accept-Language")) }

// gone answers for every link that cannot be used, whatever the reason: one page, one status.
func (d Deps) gone(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.render(w, r, nethttp.StatusNotFound, "gone", pubPage{Title: visitorLang(r).text("Link not available")})
}

// openLink resolves the token of the request; it answers by itself (and returns false) when the link is unusable.
func (d Deps) openLink(w nethttp.ResponseWriter, r *nethttp.Request) (*links.Access, bool) {
	a, err := d.Links.Open(r.Context(), r.PathValue("token"))
	if err == nil {
		return a, true
	}
	if errors.Is(err, domain.ErrLinkGone) {
		d.gone(w, r)
		return nil, false
	}
	d.Logger.ErrorContext(r.Context(), "open link", "err", err, "request_id", RequestID(r.Context()))
	d.render(w, r, nethttp.StatusInternalServerError, "error", pubPage{Title: visitorLang(r).text("Error")})
	return nil, false
}

// unlocked reports whether the visitor may see the content: the link has no password, or the request carries
// a valid grant for this very link.
func (d Deps) unlocked(r *nethttp.Request, a *links.Access) bool {
	if !a.NeedsPassword() {
		return true
	}
	c, err := r.Cookie(linkCookie)
	return err == nil && d.Links.Granted(a.Link, c.Value)
}

// visitor builds the audit event of a visitor: the actor is the link, the address is truncated.
func (d Deps) visitor(r *nethttp.Request, a *links.Access, action, rel string, res string, details map[string]any) audit.Event {
	p := "/" + a.Path
	if rel != "" {
		p += "/" + rel
	}
	return audit.Event{
		Actor: "link:" + a.Link.ID, IP: audit.TruncateIP(d.clientIP(r)), Action: action, SpaceID: a.Link.SpaceID,
		NodeUUID: a.Link.NodeUUID, Path: p, Result: res, Details: details,
	}
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	exp := int(math.Log(float64(n)) / math.Log(unit))
	exp = min(exp, 4)
	return fmt.Sprintf("%.1f %ciB", float64(n)/math.Pow(unit, float64(exp)), "KMGT"[exp-1])
}

// contentURL builds /p/<token>/<route>?path=<rel>&...
func contentURL(base, route, rel string, extra ...string) string {
	q := url.Values{}
	if rel != "" {
		q.Set("path", rel)
	}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	u := base + "/" + route
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

func pageURL(base, rel string) string {
	if rel == "" {
		return base
	}
	return base + "?" + url.Values{"path": {rel}}.Encode()
}

// previewKind says how a file can be shown on the page.
func previewKind(name string) string {
	if k, _, ok := domain.MediaTypeOf(name); ok {
		return k // "image" or "video"
	}
	switch ct, ok := inlineContentType(name); {
	case !ok:
		return ""
	case ct == "application/pdf":
		return "pdf"
	case strings.HasPrefix(ct, "audio/"):
		return "audio"
	case strings.HasPrefix(ct, "video/"):
		return "video"
	default:
		return "text"
	}
}

// hasThumb reports whether the media service can make a thumbnail of the file.
func hasThumb(name string) bool {
	_, _, ok := domain.MediaTypeOf(name)
	return ok
}

func (d Deps) publicPage(w nethttp.ResponseWriter, r *nethttp.Request) {
	a, ok := d.openLink(w, r)
	if !ok {
		return
	}
	base := "/p/" + r.PathValue("token")
	if !d.unlocked(r, a) {
		d.render(w, r, nethttp.StatusOK, "locked", pubPage{Title: visitorLang(r).text("Protected link"), Base: base})
		return
	}
	rel := r.URL.Query().Get("path")
	e, err := d.Links.Resolve(r.Context(), a, rel)
	if err != nil {
		d.gone(w, r) // outside the shared folder, or unknown: same answer as a dead link
		return
	}
	d.Links.Touch(r.Context(), a)
	d.Audit.Record(r.Context(), d.visitor(r, a, "link.access", e.Rel, domain.ResultOK, nil))
	allow, lang := a.Link.AllowDownload, visitorLang(r)
	if e.Node.Kind == domain.KindFile {
		p := pubPage{
			Title: e.Node.Name, Base: base, Name: e.Node.Name, Size: lang.size(e.Node.Size),
			Modified: lang.date(e.Node.Mtime), Quota: lang.quota(a.Link),
		}
		if allow {
			p.Download = contentURL(base, "content", e.Rel)
		}
		if e.Rel != "" {
			p.Back = pageURL(base, path.Dir(e.Rel))
			if path.Dir(e.Rel) == "." {
				p.Back = base
			}
		}
		if k := previewKind(e.Node.Name); k != "" {
			pv := &previewView{Kind: k, Name: e.Node.Name, Inline: contentURL(base, "content", e.Rel, "inline", "1")}
			if k == "image" {
				if d.Media == nil {
					pv = nil
				} else {
					pv.ThumbLarge = contentURL(base, "thumb", e.Rel, "size", "large")
				}
			}
			p.Preview = pv
		}
		d.render(w, r, nethttp.StatusOK, "file", p)
		return
	}
	kids, err := d.Links.Children(r.Context(), a, e)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	p := pubPage{Title: e.Node.Name, Base: base, Name: e.Node.Name, Quota: lang.quota(a.Link)}
	p.Crumbs = []crumb{{Name: a.Node.Name, URL: base}}
	if e.Rel != "" {
		segs := strings.Split(e.Rel, "/")
		for i := 0; i < len(segs)-1; i++ {
			p.Crumbs = append(p.Crumbs, crumb{Name: segs[i], URL: pageURL(base, strings.Join(segs[:i+1], "/"))})
		}
		p.Name = segs[len(segs)-1]
	} else {
		p.Crumbs = nil
	}
	for _, k := range kids {
		ev := entryView{Name: k.Node.Name, IsDir: k.Node.Kind == domain.KindFolder, Open: pageURL(base, k.Rel)}
		if !ev.IsDir {
			ev.Size = lang.size(k.Node.Size)
			ev.Modified = lang.date(k.Node.Mtime)
			if allow {
				ev.Download = contentURL(base, "content", k.Rel)
			}
			if d.Media != nil && hasThumb(k.Node.Name) {
				ev.Thumb = contentURL(base, "thumb", k.Rel, "size", "grid")
			}
		}
		p.Entries = append(p.Entries, ev)
	}
	d.render(w, r, nethttp.StatusOK, "folder", p)
}

// publicUnlock checks the password of a link and, when it is right, hands out the grant cookie.
func (d Deps) publicUnlock(w nethttp.ResponseWriter, r *nethttp.Request) {
	// A form post from another site could only try passwords on the visitor's behalf; refuse it anyway.
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, d.requestHost(r)) {
			d.gone(w, r)
			return
		}
	}
	a, ok := d.openLink(w, r)
	if !ok {
		return
	}
	base := "/p/" + r.PathValue("token")
	if !a.NeedsPassword() {
		nethttp.Redirect(w, r, base, nethttp.StatusSeeOther)
		return
	}
	r.Body = nethttp.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		d.render(w, r, nethttp.StatusBadRequest, "locked", pubPage{Title: visitorLang(r).text("Protected link"), Base: base, Error: visitorLang(r).text("The form could not be read.")})
		return
	}
	err := d.Links.Unlock(r.Context(), a, d.clientIP(r), r.PostForm.Get("password"))
	var rl *auth.RateLimitedError
	switch {
	case err == nil:
		val, exp := d.Links.Grant(a.Link)
		nethttp.SetCookie(w, &nethttp.Cookie{
			Name: linkCookie, Value: val, Path: base, Expires: exp,
			HttpOnly: true, Secure: !d.InsecureCookies, SameSite: nethttp.SameSiteLaxMode,
		})
		d.Audit.Record(r.Context(), d.visitor(r, a, "link.unlock", "", domain.ResultOK, nil))
		nethttp.Redirect(w, r, base, nethttp.StatusSeeOther)
	case errors.As(err, &rl):
		secs := int(math.Ceil(rl.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		d.Audit.Record(r.Context(), d.visitor(r, a, "link.password_failure", "", domain.ResultDenied, map[string]any{"locked": true}))
		d.render(w, r, nethttp.StatusTooManyRequests, "locked", pubPage{
			Title: visitorLang(r).text("Protected link"), Base: base, Error: visitorLang(r).text("Too many wrong passwords. Try again later."),
		})
	case errors.Is(err, links.ErrBadPassword):
		d.Audit.Record(r.Context(), d.visitor(r, a, "link.password_failure", "", domain.ResultDenied, nil))
		d.render(w, r, nethttp.StatusUnauthorized, "locked", pubPage{Title: visitorLang(r).text("Protected link"), Base: base, Error: visitorLang(r).text("Wrong password.")})
	default:
		d.Logger.ErrorContext(r.Context(), "link unlock", "err", err, "request_id", RequestID(r.Context()))
		d.render(w, r, nethttp.StatusInternalServerError, "error", pubPage{Title: visitorLang(r).text("Error")})
	}
}

// publicFile resolves the file a content or thumbnail request designates, behind the password.
func (d Deps) publicFile(w nethttp.ResponseWriter, r *nethttp.Request) (*links.Access, links.Entry, bool) {
	a, ok := d.openLink(w, r)
	if !ok {
		return nil, links.Entry{}, false
	}
	if !d.unlocked(r, a) {
		d.gone(w, r)
		return nil, links.Entry{}, false
	}
	e, err := d.Links.Resolve(r.Context(), a, r.URL.Query().Get("path"))
	if err != nil || e.Node.Kind != domain.KindFile {
		d.gone(w, r)
		return nil, links.Entry{}, false
	}
	return a, e, true
}

// publicContent streams a file of the link. Without inline=1 it is a download: it counts against the quota
// (every such GET does, ranged or not, so that a range cannot be used to dodge the quota), and a view-only
// link refuses it. With inline=1 the file is shown in the browser when its type allows (pictures excepted on a
// view-only link: they go through the derivative, which carries no metadata).
func (d Deps) publicContent(w nethttp.ResponseWriter, r *nethttp.Request) {
	a, e, ok := d.publicFile(w, r)
	if !ok {
		return
	}
	_, canInline := inlineContentType(e.Node.Name)
	inline := r.URL.Query().Get("inline") == "1" && canInline
	if !a.Link.AllowDownload && (!inline || previewKind(e.Node.Name) == "image") {
		d.gone(w, r)
		return
	}
	fc, err := d.Links.OpenFile(r.Context(), a, e)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrOffline) || errors.Is(err, domain.ErrSuspended) {
			d.gone(w, r)
			return
		}
		d.Logger.ErrorContext(r.Context(), "open shared file", "err", err, "request_id", RequestID(r.Context()))
		d.render(w, r, nethttp.StatusInternalServerError, "error", pubPage{Title: visitorLang(r).text("Error")})
		return
	}
	if !inline && r.Method == nethttp.MethodGet {
		if err := d.Links.ClaimDownload(r.Context(), a); err != nil {
			_ = fc.Content.Close()
			if errors.Is(err, domain.ErrLinkGone) {
				d.gone(w, r)
				return
			}
			d.Logger.ErrorContext(r.Context(), "claim download", "err", err, "request_id", RequestID(r.Context()))
			d.render(w, r, nethttp.StatusInternalServerError, "error", pubPage{Title: visitorLang(r).text("Error")})
			return
		}
		d.Audit.Record(r.Context(), d.visitor(r, a, "link.download", e.Rel, domain.ResultOK, map[string]any{"name": e.Node.Name, "size": fc.Size}))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	serveFile(w, r, fc)
}

// serveThumbFile sends a cached WebP derivative.
func (d Deps) serveThumbFile(w nethttp.ResponseWriter, r *nethttp.Request, t domain.Thumb) {
	f, err := os.Open(t.Path)
	if err != nil {
		d.gone(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		nethttp.Error(w, "internal error", nethttp.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/webp")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=300")
	nethttp.ServeContent(w, r, "", fi.ModTime(), f)
}

// publicThumb serves the grid or large derivative of a picture or video of the link. Derivatives are
// re-encoded without metadata (no EXIF, no GPS). A picture small enough to stand for its own large version is
// only served as such when the link allows the download of the original anyway; otherwise the grid
// derivative is used.
func (d Deps) publicThumb(w nethttp.ResponseWriter, r *nethttp.Request) {
	a, e, ok := d.publicFile(w, r)
	if !ok {
		return
	}
	if d.Media == nil || !hasThumb(e.Node.Name) {
		d.gone(w, r)
		return
	}
	large := false
	switch r.URL.Query().Get("size") {
	case "", "grid":
	case "large":
		large = true
	default:
		d.gone(w, r)
		return
	}
	var t domain.Thumb
	var err error
	wait := time.NewTimer(0)
	if !wait.Stop() {
		<-wait.C
	}
	defer wait.Stop()
	for i := 0; i < 25; i++ { // a derivative that is not ready is generated with priority: wait a little
		if large {
			t, err = d.Media.Large(r.Context(), a.Link.SpaceID, e.Node.UUID)
		} else {
			t, err = d.Media.Thumbnail(r.Context(), a.Link.SpaceID, e.Node.UUID)
		}
		if err != nil || t.State != domain.ThumbQueued {
			break
		}
		wait.Reset(200 * time.Millisecond)
		select {
		case <-r.Context().Done():
			return
		case <-wait.C:
		}
	}
	if err == nil && large && t.State == domain.ThumbOriginal && !a.Link.AllowDownload {
		large = false
		t, err = d.Media.Thumbnail(r.Context(), a.Link.SpaceID, e.Node.UUID)
	}
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			d.gone(w, r)
			return
		}
		d.Logger.ErrorContext(r.Context(), "public thumbnail", "err", err, "request_id", RequestID(r.Context()))
		nethttp.Error(w, "internal error", nethttp.StatusInternalServerError)
		return
	}
	switch t.State {
	case domain.ThumbQueued:
		w.Header().Set("Retry-After", "2")
		nethttp.Error(w, "not ready", nethttp.StatusServiceUnavailable)
	case domain.ThumbOriginal: // only reached when the download is allowed
		fc, err := d.Links.OpenFile(r.Context(), a, e)
		if err != nil {
			d.gone(w, r)
			return
		}
		q := r.URL.Query()
		q.Set("inline", "1")
		r.URL.RawQuery = q.Encode()
		w.Header().Set("Cache-Control", "private, max-age=300")
		serveFile(w, r, fc)
	case domain.ThumbReady:
		d.serveThumbFile(w, r, t)
	default:
		nethttp.Error(w, "no thumbnail", nethttp.StatusNotFound)
	}
}
