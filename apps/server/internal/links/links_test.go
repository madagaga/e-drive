package links

import (
	"errors"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestCleanRel(t *testing.T) {
	ok := map[string]string{"": "", "/": "", "a": "a", "/a/b/": "a/b", "a b/c.txt": "a b/c.txt", "é/ü": "é/ü"}
	for in, want := range ok {
		segs, err := CleanRel(in)
		if err != nil || strings.Join(segs, "/") != want {
			t.Errorf("CleanRel(%q) = %v, %v; want %q", in, segs, err, want)
		}
	}
	for _, in := range []string{
		"..", "../x", "a/../b", "a/..", "./a", "a/./b", "a//b", `a\b`, `..\x`, "a\x00b", ".vault", "a/.vault/b", ".edrive-tmp-x",
		"\xff\xfe",
	} {
		if _, err := CleanRel(in); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("CleanRel(%q) = %v, want ErrNotFound", in, err)
		}
	}
}

func TestLinkStatusOrder(t *testing.T) {
	now := time.Now()
	l := domain.Link{ExpiresAt: now.Add(time.Hour), MaxDownloads: 2}
	if l.Status(now) != domain.LinkActive {
		t.Fatal("active")
	}
	l.Downloads = 2
	if l.Status(now) != domain.LinkExhausted {
		t.Fatal("exhausted")
	}
	if l.Status(now.Add(2*time.Hour)) != domain.LinkExpired {
		t.Fatal("expired wins over exhausted")
	}
	r := now
	l.RevokedAt = &r
	if l.Status(now) != domain.LinkRevoked {
		t.Fatal("revoked wins")
	}
}

func TestGrantIsBoundToTheLink(t *testing.T) {
	clk := time.Now()
	s := New(Config{Now: func() time.Time { return clk }})
	a := domain.Link{ID: "a", TokenHash: "ha", PasswordHash: "pa"}
	b := domain.Link{ID: "b", TokenHash: "hb", PasswordHash: "pa"}
	v, _ := s.Grant(a)
	if !s.Granted(a, v) {
		t.Fatal("own grant refused")
	}
	if s.Granted(b, v) {
		t.Fatal("grant of another link accepted")
	}
	changed := a
	changed.PasswordHash = "other"
	if s.Granted(changed, v) {
		t.Fatal("grant survives a password change")
	}
	rotated := a
	rotated.TokenHash = "new"
	if s.Granted(rotated, v) {
		t.Fatal("grant survives a token replacement")
	}
	if s.Granted(a, v+"0") || s.Granted(a, "") || s.Granted(a, "x.y") {
		t.Fatal("malformed grant accepted")
	}
	clk = clk.Add(GrantTTL + time.Second)
	if s.Granted(a, v) {
		t.Fatal("expired grant accepted")
	}
	// Another service instance (another key, e.g. after a restart) does not accept it either.
	clk = clk.Add(-GrantTTL)
	if New(Config{Now: func() time.Time { return clk }}).Granted(a, v) {
		t.Fatal("grant accepted by a different key")
	}
	if !s.Granted(domain.Link{ID: "free"}, "") {
		t.Fatal("a link without password needs no grant")
	}
}

func TestTokenShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		tok, err := newToken()
		if err != nil || len(tok) != TokenLen || seen[tok] {
			t.Fatalf("token %q: %v", tok, err)
		}
		seen[tok] = true
		if len(HashToken(tok)) != 64 || strings.Contains(HashToken(tok), tok) {
			t.Fatal("hash")
		}
	}
}
