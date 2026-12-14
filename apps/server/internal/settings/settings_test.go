package settings

import (
	"context"
	"errors"
	"testing"
	"time"

	"e-drive/internal/domain"
)

type memStore struct{ m map[string]string }

func (s *memStore) ListSettings(context.Context) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range s.m {
		out[k] = v
	}
	return out, nil
}
func (s *memStore) SetSetting(_ context.Context, k, v string) error { s.m[k] = v; return nil }
func (s *memStore) DeleteSetting(_ context.Context, k string) error { delete(s.m, k); return nil }

var defaults = Values{
	MaxUploadSize: 20 << 30, MiniScan: true, ScanInterval: 24 * time.Hour, ScanStableAfter: 10 * time.Second,
	LinkMaxDays: 90, AuditRetention: 365 * 24 * time.Hour,
}

func newSvc(t *testing.T, store *memStore, env ...string) *Service {
	t.Helper()
	set := map[string]bool{}
	for _, e := range env {
		set[e] = true
	}
	s, err := New(context.Background(), Config{Store: store, Defaults: defaults, EnvSet: set})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDefaultsApplyWithoutStoredValues(t *testing.T) {
	s := newSvc(t, &memStore{m: map[string]string{}})
	if s.MaxUploadSize() != 20<<30 || !s.MiniScan() || s.ScanInterval() != 24*time.Hour || s.ScanStableAfter() != 10*time.Second ||
		s.LinkMaxDays() != 90 || s.AuditRetention() != 365*24*time.Hour {
		t.Fatalf("unexpected defaults: %+v", s.List())
	}
	for _, p := range s.List() {
		if p.Source != SourceDefault || p.Locked {
			t.Errorf("%s: source %s locked %v", p.Key, p.Source, p.Locked)
		}
	}
}

func TestStoredValueAppliesLiveAndPersists(t *testing.T) {
	store := &memStore{m: map[string]string{}}
	s := newSvc(t, store)
	ch, err := s.Set(context.Background(), KeyLinkMaxDays, "30")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Old != "90" || ch.New != "30" {
		t.Errorf("change = %+v", ch)
	}
	if s.LinkMaxDays() != 30 { // effective at once, no restart
		t.Errorf("LinkMaxDays = %d", s.LinkMaxDays())
	}
	if store.m[KeyLinkMaxDays] != "30" {
		t.Errorf("not persisted: %v", store.m)
	}
	if _, err := s.Set(context.Background(), KeyMiniScan, "false"); err != nil || s.MiniScan() {
		t.Errorf("miniscan: %v %v", err, s.MiniScan())
	}
	if _, err := s.Set(context.Background(), KeyScanInterval, "0"); err != nil || s.ScanInterval() != 0 {
		t.Errorf("scan interval 0 (disabled) must be accepted: %v %v", err, s.ScanInterval())
	}
	// A restart reads what was stored.
	s2 := newSvc(t, store)
	if s2.LinkMaxDays() != 30 || s2.MiniScan() || s2.ScanInterval() != 0 {
		t.Errorf("after restart: %+v", s2.List())
	}
	// An empty value goes back to the default.
	ch, err = s2.Set(context.Background(), KeyLinkMaxDays, "")
	if err != nil || ch.New != "90" || s2.LinkMaxDays() != 90 {
		t.Errorf("reset: %+v %v", ch, err)
	}
	if _, ok := store.m[KeyLinkMaxDays]; ok {
		t.Error("reset did not delete the stored value")
	}
}

func TestEnvironmentWinsAndLocks(t *testing.T) {
	store := &memStore{m: map[string]string{KeyLinkMaxDays: "30"}}
	s := newSvc(t, store, "EDRIVE_LINK_MAX_DAYS")
	if s.LinkMaxDays() != 90 { // the default carries the environment value; the stored one is shadowed
		t.Errorf("LinkMaxDays = %d, want the environment value", s.LinkMaxDays())
	}
	_, err := s.Set(context.Background(), KeyLinkMaxDays, "10")
	if !errors.Is(err, ErrLocked) || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err = %v, want ErrLocked", err)
	}
	var found bool
	for _, p := range s.List() {
		if p.Key == KeyLinkMaxDays {
			found = true
			if !p.Locked || p.Source != SourceEnv || p.Env != "EDRIVE_LINK_MAX_DAYS" {
				t.Errorf("param = %+v", p)
			}
		}
	}
	if !found {
		t.Fatal("setting not listed")
	}
	if store.m[KeyLinkMaxDays] != "30" {
		t.Error("a locked setting must not touch the store")
	}
}

func TestBoundsAreValidated(t *testing.T) {
	s := newSvc(t, &memStore{m: map[string]string{}})
	ctx := context.Background()
	bad := []struct{ key, value string }{
		{KeyMaxUploadSize, "1024"}, {KeyMaxUploadSize, "-5"}, {KeyMaxUploadSize, "lots"}, {KeyMaxUploadSize, "9999999999999999999"},
		{KeyMiniScan, "maybe"},
		{KeyScanInterval, "30"}, {KeyScanInterval, "99999999999"},
		{KeyScanStableAfter, "-1"}, {KeyScanStableAfter, "7200"},
		{KeyLinkMaxDays, "0"}, {KeyLinkMaxDays, "3651"}, {KeyLinkMaxDays, "1.5"},
		{KeyAuditRetention, "3600"},
	}
	for _, c := range bad {
		if _, err := s.Set(ctx, c.key, c.value); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Set(%s, %q) = %v, want ErrInvalid", c.key, c.value, err)
		}
	}
	good := []struct{ key, value string }{
		{KeyMaxUploadSize, "1048576"}, {KeyScanInterval, "60"}, {KeyScanStableAfter, "0"}, {KeyLinkMaxDays, "3650"},
		{KeyAuditRetention, "0"}, {KeyAuditRetention, "86400"}, {KeyMiniScan, "TRUE"},
	}
	for _, c := range good {
		if _, err := s.Set(ctx, c.key, c.value); err != nil {
			t.Errorf("Set(%s, %q) = %v", c.key, c.value, err)
		}
	}
	if _, err := s.Set(ctx, "nope", "1"); !errors.Is(err, ErrUnknownKey) || !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown key: %v", err)
	}
	// Refused values changed nothing.
	if s.MaxUploadSize() != 1<<20 {
		t.Errorf("MaxUploadSize = %d", s.MaxUploadSize())
	}
}

func TestInvalidStoredValueIsIgnored(t *testing.T) {
	s := newSvc(t, &memStore{m: map[string]string{KeyLinkMaxDays: "99999", "stale": "x"}})
	if s.LinkMaxDays() != 90 {
		t.Errorf("LinkMaxDays = %d, want the default", s.LinkMaxDays())
	}
}

func TestSimilarThresholdDefaultBoundsAndMapping(t *testing.T) {
	s := newSvc(t, &memStore{m: map[string]string{}})
	if s.SimilarDistance() != domain.DefaultSimilarDistance {
		t.Fatalf("default distance = %d", s.SimilarDistance())
	}
	for _, bad := range []string{"82", "99", "100", "0", "-5", "abc", "90.5"} {
		if _, err := s.Set(context.Background(), KeySimilarThreshold, bad); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Set(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	for pct, want := range map[string]int{"98": 1, "91": 6, "83": 11} {
		if _, err := s.Set(context.Background(), KeySimilarThreshold, pct); err != nil {
			t.Fatalf("Set(%s): %v", pct, err)
		}
		if got := s.SimilarDistance(); got != want {
			t.Errorf("%s%% -> distance %d, want %d", pct, got, want)
		}
	}
	if _, err := s.Set(context.Background(), KeySimilarThreshold, ""); err != nil || s.SimilarDistance() != domain.DefaultSimilarDistance {
		t.Fatalf("reset: %v, distance %d", err, s.SimilarDistance())
	}
}

func TestOnChangeFiresOnlyForARealChange(t *testing.T) {
	s := newSvc(t, &memStore{m: map[string]string{}})
	var got []Change
	s.OnChange(func(c Change) { got = append(got, c) })
	ctx := context.Background()
	for _, v := range []string{"91", "95", "95", ""} { // default, change, same, back to the default
		if _, err := s.Set(ctx, KeySimilarThreshold, v); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || got[0].New != "95" || got[1].New != "91" {
		t.Fatalf("changes = %+v", got)
	}
	if _, err := s.Set(ctx, KeySimilarThreshold, "70"); err == nil || len(got) != 2 {
		t.Fatalf("a refused value must not notify: %v %+v", err, got)
	}
}
