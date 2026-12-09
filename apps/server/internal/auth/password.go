// Package auth implements the authentication business logic: Argon2id
// passwords, TOTP, recovery codes, sessions and brute-force protection. It
// knows nothing about HTTP or SQLite.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Params are the Argon2id cost parameters.
type Params struct {
	Memory      uint32 // KiB
	Time        uint32 // iterations
	Parallelism uint8
}

const (
	saltLen = 16
	keyLen  = 32

	// Calibration search space: memory between 19 MiB and 32 MiB, parallelism 1.
	minMemoryKiB = 19 * 1024
	maxMemoryKiB = 32 * 1024
	maxTime      = 12

	// DefaultHashTarget is the calibration target for one password hash.
	DefaultHashTarget = 500 * time.Millisecond
)

// DefaultParams are used until Calibrate runs (OWASP minimum for Argon2id).
var DefaultParams = Params{Memory: minMemoryKiB, Time: 2, Parallelism: 1}

// Hash encodes password as a PHC string:
// $argon2id$v=19$m=<KiB>,t=<iterations>,p=<lanes>$<salt>$<hash> (unpadded base64).
func Hash(password string, p Params) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Parallelism, keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Parallelism, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// ErrBadHash indicates a stored hash that cannot be parsed.
var ErrBadHash = errors.New("malformed password hash")

// Verify reports whether password matches the PHC-encoded hash. A malformed
// hash returns ErrBadHash.
func Verify(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, ErrBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrBadHash
	}
	var p Params
	var par uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &par); err != nil {
		return false, ErrBadHash
	}
	if par == 0 || par > 16 || p.Time == 0 || p.Time > 100 || p.Memory < 8 || p.Memory > 1<<20 {
		return false, ErrBadHash
	}
	p.Parallelism = uint8(par)
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, ErrBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, ErrBadHash
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// Calibrate picks the cheapest parameters whose hash takes at least target,
// searching memory 19..32 MiB, parallelism 1 and iterations 1..12. If the
// machine is too fast for the whole range the strongest candidate is returned.
// measure times one hash with the given parameters (injectable for tests).
func Calibrate(target time.Duration, measure func(Params) time.Duration) Params {
	if measure == nil {
		measure = measureHash
	}
	best := Params{Memory: maxMemoryKiB, Time: maxTime, Parallelism: 1}
	for _, mem := range []uint32{minMemoryKiB, maxMemoryKiB} {
		for t := uint32(1); t <= maxTime; t++ {
			p := Params{Memory: mem, Time: t, Parallelism: 1}
			if measure(p) >= target {
				return p
			}
		}
	}
	return best
}

func measureHash(p Params) time.Duration {
	start := time.Now()
	argon2.IDKey([]byte("calibration"), make([]byte, saltLen), p.Time, p.Memory, p.Parallelism, keyLen)
	return time.Since(start)
}
