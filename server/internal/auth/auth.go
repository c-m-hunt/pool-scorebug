// Package auth holds the credential primitives: password hashing, secret tokens
// and login throttling.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/maphash"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id with the OWASP minimum of 19 MiB. Memory is the scarce resource in
// the cluster, so the number of hashes that can run at once is also limited:
// a login flood queues instead of getting the pod killed.
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	maxHashes    = 2
)

var (
	ErrBusy    = errors.New("too many sign-ins at the same time")
	hashSlots  = make(chan struct{}, maxHashes)
	dummyHash  = sync.OnceValue(func() string { return encodeHash(rand.Text(), []byte("0123456789abcdef")) })
	b64        = base64.RawStdEncoding
	hashPrefix = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2.Version, argonMemory, argonTime, argonThreads)
)

func encodeHash(password string, salt []byte) string {
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return hashPrefix + b64.EncodeToString(salt) + "$" + b64.EncodeToString(key)
}

func acquire(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case hashSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ErrBusy
	}
}

func HashPassword(ctx context.Context, password string) (string, error) {
	if err := acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-hashSlots }()
	salt := make([]byte, 16)
	rand.Read(salt)
	return encodeHash(password, salt), nil
}

// CheckPassword compares password with hash. An empty hash means the account
// does not exist: the same work is done so that the time taken does not say so.
func CheckPassword(ctx context.Context, hash, password string) (bool, error) {
	if err := acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-hashSlots }()

	exists := hash != ""
	if !exists {
		hash = dummyHash()
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unrecognised password hash")
	}
	var memory, passes uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads); err != nil {
		return false, fmt.Errorf("password hash parameters: %w", err)
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1 && exists, nil
}

// PasswordProblem says what is wrong with a new password, or "".
func PasswordProblem(password, email string) string {
	n := utf8.RuneCountInString(password)
	local, _, _ := strings.Cut(email, "@")
	switch {
	case n < 12:
		return "Use a password of at least 12 characters"
	case n > 128:
		return "Use a password of 128 characters or fewer"
	case len(local) >= 4 && strings.Contains(strings.ToLower(password), strings.ToLower(local)):
		return "Do not use your email address in your password"
	case strings.Count(password, password[:1]) == len(password):
		return "Use a password with more than one different character"
	}
	return ""
}

// NewToken returns a secret with at least 128 bits of randomness.
func NewToken() string { return rand.Text() }

// HashToken is how session and invite tokens are stored, so that a copy of the
// database does not contain anything that can be used to sign in. A fast hash
// is correct here: the input is random, so it cannot be guessed.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Throttle slows password guessing against one account.
//
// It is per account because the cluster's load balancer hides client addresses,
// so a per-address limit would be one limit shared by everybody. Accounts map to
// a fixed number of buckets with a secret seed: memory use cannot grow, the
// answer is the same for accounts that do not exist, and nobody can aim for
// another account's bucket.
type Throttle struct {
	mu      sync.Mutex
	seed    maphash.Seed
	buckets [4096]bucket
}

type bucket struct {
	failures int
	last     time.Time
}

const (
	freeFailures = 5
	maxDelay     = 5 * time.Minute
	forgetAfter  = time.Hour
)

func NewThrottle() *Throttle { return &Throttle{seed: maphash.MakeSeed()} }

func (t *Throttle) bucket(account string) *bucket {
	return &t.buckets[maphash.String(t.seed, account)%uint64(len(t.buckets))]
}

// Attempt records an attempt and returns how long to wait if it is refused. It
// counts before the password is checked, so that parallel guesses cannot all
// pass before the first one fails.
func (t *Throttle) Attempt(account string, now time.Time) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := t.bucket(account)
	if now.Sub(b.last) > forgetAfter {
		*b = bucket{}
	}
	if b.failures >= freeFailures {
		delay := min(time.Second<<min(b.failures-freeFailures, 10), maxDelay)
		if wait := b.last.Add(delay).Sub(now); wait > 0 {
			return wait
		}
	}
	b.failures++
	b.last = now
	return 0
}

func (t *Throttle) Succeeded(account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	*t.bucket(account) = bucket{}
}
