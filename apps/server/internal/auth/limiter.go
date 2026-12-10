package auth

import (
	"sync"
	"time"
)

// Limiter progressively locks keys (client IPs, the account) after repeated
// failures: after Threshold failures within Window the key is locked for
// BaseLock, then each further failure doubles the lock up to MaxLock. State
// is in memory only and is forgotten after a quiet Window.
type Limiter struct {
	Threshold int
	Window    time.Duration
	BaseLock  time.Duration
	MaxLock   time.Duration
	Now       func() time.Time

	mu      sync.Mutex
	entries map[string]*limitEntry
}

type limitEntry struct {
	first, last time.Time
	count       int
	lockouts    int
	lockedUntil time.Time
}

// NewLimiter returns a limiter with the standard policy (5 failures in
// 15 minutes, lock 1 minute doubling up to 1 hour).
func NewLimiter(now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{Threshold: 5, Window: 15 * time.Minute, BaseLock: time.Minute, MaxLock: time.Hour, Now: now}
}

// Check returns how long the caller must wait, or 0 when none of the keys is locked.
func (l *Limiter) Check(keys ...string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	var wait time.Duration
	for _, k := range keys {
		if e, ok := l.entries[k]; ok && now.Before(e.lockedUntil) {
			wait = max(wait, e.lockedUntil.Sub(now))
		}
	}
	return wait
}

// Fail records a failure for every key. It reports whether one of the keys is locked by this failure.
func (l *Limiter) Fail(keys ...string) (locked bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	if l.entries == nil {
		l.entries = make(map[string]*limitEntry)
	}
	if len(l.entries) > 1024 {
		l.prune(now)
	}
	for _, k := range keys {
		e := l.entries[k]
		if e != nil && l.stale(e, now) {
			e = nil
		}
		if e == nil {
			e = &limitEntry{first: now}
			l.entries[k] = e
		}
		e.last = now
		e.count++
		if e.count >= l.Threshold {
			e.lockouts++
			lock := l.BaseLock
			for i := 1; i < e.lockouts && lock < l.MaxLock; i++ {
				lock *= 2
			}
			e.lockedUntil = now.Add(min(lock, l.MaxLock))
			locked = true
		}
	}
	return locked
}

// Reset forgets the keys (after a successful login).
func (l *Limiter) Reset(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		delete(l.entries, k)
	}
}

// stale reports whether the entry no longer counts. Before the first lock the
// window runs from the first failure; afterwards from the last failure or the end of the lock, so that
// the escalation survives until the key has been quiet for a whole window.
func (l *Limiter) stale(e *limitEntry, now time.Time) bool {
	if now.Before(e.lockedUntil) {
		return false
	}
	if e.lockouts == 0 {
		return now.Sub(e.first) > l.Window
	}
	ref := e.last
	if e.lockedUntil.After(ref) {
		ref = e.lockedUntil
	}
	return now.Sub(ref) > l.Window
}

func (l *Limiter) prune(now time.Time) {
	for k, e := range l.entries {
		if l.stale(e, now) {
			delete(l.entries, k)
		}
	}
}
