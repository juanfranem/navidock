// Package auth holds NaviDock's optional login: users, password hashes,
// sessions, login throttling and the access gate (ADR 0012, ADR 0013).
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

// Argon2id parameters: OWASP's low-memory profile (ADR 0013 Q3).
const (
	argonMemory  = 7 * 1024 // KiB
	argonTime    = 5
	argonThreads = 1
	argonSaltLen = 16
	argonKeyLen  = 32
)

var phcPrefix = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2.Version, argonMemory, argonTime, argonThreads)

// hashSlot lets one hash run at a time, so memory stays at ~7 MiB however
// many logins arrive together.
var hashSlot = make(chan struct{}, 1)

// hashHook is a test seam observing concurrent hashes; nil in production.
var hashHook func() (done func())

// hashWait bounds how long a request waits for the hash slot, so a flood of
// logins makes others fail fast with ErrBusy instead of queueing forever.
var hashWait = 5 * time.Second

// ErrBusy is returned when too many password checks are already waiting.
var ErrBusy = errors.New("auth: too many password checks in progress")

func argonKey(password string, salt []byte) ([]byte, error) {
	timer := time.NewTimer(hashWait)
	defer timer.Stop()
	select {
	case hashSlot <- struct{}{}:
	case <-timer.C:
		return nil, ErrBusy
	}
	defer func() { <-hashSlot }()
	if hashHook != nil {
		defer hashHook()()
	}
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen), nil
}

// hashPassword returns the PHC string of password with a random salt.
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := argonKey(password, salt)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return phcPrefix + enc.EncodeToString(salt) + "$" + enc.EncodeToString(key), nil
}

// verifyPassword reports whether password matches hash. Only hashes made with
// the current parameters are accepted, so a tampered file cannot make a login
// cost gigabytes of memory. The error is ErrBusy only.
func verifyPassword(password, hash string) (bool, error) {
	rest, ok := strings.CutPrefix(hash, phcPrefix)
	if !ok {
		return false, nil
	}
	saltB64, keyB64, ok := strings.Cut(rest, "$")
	if !ok {
		return false, nil
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(saltB64)
	if err != nil || len(salt) != argonSaltLen {
		return false, nil
	}
	want, err := enc.DecodeString(keyB64)
	if err != nil || len(want) != argonKeyLen {
		return false, nil
	}
	got, err := argonKey(password, salt)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash is verified against when a username does not exist, so unknown
// users cost the same time as wrong passwords. It is a well-formed hash of no
// known password (random salt and key), so nothing ever matches it.
const dummyHash = "$argon2id$v=19$m=7168,t=5,p=1$yAeVBgAUvTzEkLfxnM8epw$J07mOYvsy8D2i5t8+Der8LHQh4AG8WH/AGWSEcrlS9E"
