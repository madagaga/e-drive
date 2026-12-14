// Package federation lets two e-drive instances share files: the issuer (Alice) exposes the /fed/v1 API behind a
// public link that the recipient (Bob) claimed, and the recipient shows the share as a remote disk.
//
// Every /fed/v1 request is signed with an HTTP Message Signature (RFC 9421, Ed25519). This file holds the
// signature scheme; it uses the standard library only.
package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Header names of the scheme.
const (
	HeaderSignature      = "Signature"
	HeaderSignatureInput = "Signature-Input"
	HeaderDigest         = "Content-Digest"
	// HeaderAudience carries the instance id of the receiver: a signed request cannot be replayed against another
	// instance.
	HeaderAudience = "X-Edrive-Audience"

	sigLabel = "sig"
	sigAlg   = "ed25519"
	// MaxSkew is how far the creation time of a signature may be from the clock of the receiver.
	MaxSkew = 5 * time.Minute
)

// ErrBadSignature is returned for a missing, malformed, stale, replayed or wrong signature.
var ErrBadSignature = errors.New("bad signature")

func bad(format string, a ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, a...), ErrBadSignature)
}

// Signer signs the requests of this instance.
type Signer struct {
	ID   string // instance id, sent as keyid
	Priv ed25519.PrivateKey
	Now  func() time.Time
}

func (s Signer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func digestOf(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// Sign adds the signature headers to req. body is the content of the request when it is a small JSON document
// (it is then covered through Content-Digest); pass nil for the others. audience is the instance id of the receiver.
func (s Signer) Sign(req *http.Request, audience string, body []byte) error {
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("nonce: %w", err)
	}
	req.Header.Set(HeaderAudience, audience)
	comps := []string{"@method", "@path", "@query", strings.ToLower(HeaderAudience)}
	if body != nil {
		req.Header.Set(HeaderDigest, digestOf(body))
		comps = append(comps, "content-digest")
	}
	params := sigParams(comps, s.now().Unix(), s.ID, base64.RawURLEncoding.EncodeToString(nonce))
	base, err := signatureBase(req, comps, params)
	if err != nil {
		return err
	}
	sig := ed25519.Sign(s.Priv, []byte(base))
	req.Header.Set(HeaderSignatureInput, sigLabel+"="+params)
	req.Header.Set(HeaderSignature, sigLabel+"=:"+base64.StdEncoding.EncodeToString(sig)+":")
	return nil
}

func sigParams(comps []string, created int64, keyid, nonce string) string {
	q := make([]string, len(comps))
	for i, c := range comps {
		q[i] = `"` + c + `"`
	}
	return fmt.Sprintf(`(%s);created=%d;keyid="%s";alg="%s";nonce="%s"`, strings.Join(q, " "), created, keyid, sigAlg, nonce)
}

// component returns the value of a covered component of the request.
func component(r *http.Request, name string) (string, error) {
	switch name {
	case "@method":
		return r.Method, nil
	case "@path":
		return r.URL.EscapedPath(), nil
	case "@query":
		return "?" + r.URL.RawQuery, nil
	}
	if strings.HasPrefix(name, "@") {
		return "", bad("unsupported component %q", name)
	}
	vals := r.Header.Values(name)
	if len(vals) == 0 {
		return "", bad("covered header %q is missing", name)
	}
	return strings.TrimSpace(strings.Join(vals, ", ")), nil
}

func signatureBase(r *http.Request, comps []string, params string) (string, error) {
	var b strings.Builder
	for _, c := range comps {
		v, err := component(r, c)
		if err != nil {
			return "", err
		}
		b.WriteString(`"` + c + `": ` + v + "\n")
	}
	b.WriteString(`"@signature-params": ` + params)
	return b.String(), nil
}

// parsedInput is a parsed Signature-Input member.
type parsedInput struct {
	comps   []string
	raw     string // the member value, "(...);created=..." as signed
	created int64
	keyid   string
	alg     string
	nonce   string
}

func parseInput(h string) (parsedInput, error) {
	var p parsedInput
	prefix := sigLabel + "="
	if !strings.HasPrefix(h, prefix) {
		return p, bad("no %q signature", sigLabel)
	}
	p.raw = strings.TrimPrefix(h, prefix)
	if !strings.HasPrefix(p.raw, "(") {
		return p, bad("malformed signature input")
	}
	end := strings.IndexByte(p.raw, ')')
	if end < 0 {
		return p, bad("malformed signature input")
	}
	for _, c := range strings.Fields(p.raw[1:end]) {
		if len(c) < 2 || c[0] != '"' || c[len(c)-1] != '"' {
			return p, bad("malformed component list")
		}
		p.comps = append(p.comps, c[1:len(c)-1])
	}
	for _, kv := range strings.Split(p.raw[end+1:], ";") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		switch k {
		case "created":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return p, bad("malformed created")
			}
			p.created = n
		case "keyid":
			p.keyid = v
		case "alg":
			p.alg = v
		case "nonce":
			p.nonce = v
		}
	}
	return p, nil
}

// KeyLookup returns the pinned public key of an instance.
type KeyLookup func(ctx context.Context, instanceID string) (ed25519.PublicKey, error)

// Verifier checks the signatures received by this instance.
type Verifier struct {
	// Audience is the instance id of this instance: the value every request must carry in HeaderAudience.
	Audience func() string
	Now      func() time.Time

	// Nonces is the persistent replay cache: it survives a restart. When nil, the nonces are only kept in memory.
	Nonces NonceStore

	mu   sync.Mutex
	seen map[string]time.Time // keyid|nonce -> expiry of the entry (used when Nonces is nil)
}

// NonceStore records the nonces of the verified signatures.
type NonceStore interface {
	// RememberNonce records the nonce until expires and reports false when it was already recorded (a replay).
	RememberNonce(ctx context.Context, keyID, nonce string, expires time.Time) (fresh bool, err error)
}

// nonceMargin keeps a nonce a little beyond the end of the time window of its signature.
const nonceMargin = time.Minute

func (v *Verifier) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

// remember records a nonce and reports false when it was already seen (replay).
func (v *Verifier) remember(key string, now time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.seen == nil {
		v.seen = map[string]time.Time{}
	}
	if len(v.seen) > 1024 { // sweep
		for k, exp := range v.seen {
			if now.After(exp) {
				delete(v.seen, k)
			}
		}
	}
	if exp, ok := v.seen[key]; ok && now.Before(exp) {
		return false
	}
	v.seen[key] = now.Add(2 * MaxSkew)
	return true
}

// Verify checks the signature of r and returns the instance id that signed it. body is the content of the request
// when it carries a JSON document (nil otherwise); a JSON body must be covered by a valid Content-Digest. lookup
// supplies the key pinned for the keyid.
func (v *Verifier) Verify(ctx context.Context, r *http.Request, body []byte, lookup KeyLookup) (string, error) {
	in, err := parseInput(r.Header.Get(HeaderSignatureInput))
	if err != nil {
		return "", err
	}
	if in.alg != sigAlg || in.keyid == "" || in.nonce == "" || in.created == 0 {
		return "", bad("incomplete signature parameters")
	}
	covered := map[string]bool{}
	for _, c := range in.comps {
		covered[c] = true
	}
	for _, need := range []string{"@method", "@path", "@query", strings.ToLower(HeaderAudience)} {
		if !covered[need] {
			return "", bad("component %q is not covered", need)
		}
	}
	if body != nil && !covered["content-digest"] {
		return "", bad("the body is not covered")
	}
	now := v.now()
	if d := now.Sub(time.Unix(in.created, 0)); d > MaxSkew || d < -MaxSkew {
		return "", bad("signature outside the time window")
	}
	if r.Header.Get(HeaderAudience) != v.Audience() {
		return "", bad("wrong audience")
	}
	if body != nil && r.Header.Get(HeaderDigest) != digestOf(body) {
		return "", bad("content digest mismatch")
	}
	sigHdr := r.Header.Get(HeaderSignature)
	enc, ok := strings.CutPrefix(sigHdr, sigLabel+"=:")
	if !ok || !strings.HasSuffix(enc, ":") {
		return "", bad("malformed signature")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(enc, ":"))
	if err != nil {
		return "", bad("malformed signature")
	}
	pub, err := lookup(ctx, in.keyid)
	if err != nil {
		return "", bad("unknown instance")
	}
	base, err := signatureBase(r, in.comps, in.raw)
	if err != nil {
		return "", err
	}
	if !ed25519.Verify(pub, []byte(base), sig) {
		return "", bad("signature does not verify")
	}
	// Only a signature that verified is remembered, so that an attacker cannot burn nonces of others.
	if v.Nonces != nil {
		// A signature is only accepted while now is within MaxSkew of created, so a replay is only possible until
		// created+MaxSkew: the nonce is kept until then (plus a margin).
		fresh, err := v.Nonces.RememberNonce(ctx, in.keyid, in.nonce, time.Unix(in.created, 0).Add(MaxSkew+nonceMargin))
		if err != nil {
			return "", fmt.Errorf("remember nonce: %w", err) // fail closed: not a bad signature, a server error
		}
		if !fresh {
			return "", bad("replayed request")
		}
	} else if !v.remember(in.keyid+"|"+in.nonce, now) {
		return "", bad("replayed request")
	}
	return in.keyid, nil
}
