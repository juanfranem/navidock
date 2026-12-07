// Package auth holds NaviDock's optional login: users, password hashes,
// sessions, login throttling and the access gate (ADR 0012, ADR 0013).
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"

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

func argonKey(password string, salt []byte) []byte {
	hashSlot <- struct{}{}
	defer func() { <-hashSlot }()
	if hashHook != nil {
		defer hashHook()()
	}
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
}

// hashPassword returns the PHC string of password with a random salt.
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argonKey(password, salt)
	enc := base64.RawStdEncoding
	return phcPrefix + enc.EncodeToString(salt) + "$" + enc.EncodeToString(key), nil
}

// verifyPassword reports whether password matches hash. Only hashes made with
// the current parameters are accepted, so a tampered file cannot make a login
// cost gigabytes of memory.
func verifyPassword(password, hash string) bool {
	rest, ok := strings.CutPrefix(hash, phcPrefix)
	if !ok {
		return false
	}
	saltB64, keyB64, ok := strings.Cut(rest, "$")
	if !ok {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(saltB64)
	if err != nil || len(salt) != argonSaltLen {
		return false
	}
	want, err := enc.DecodeString(keyB64)
	if err != nil || len(want) != argonKeyLen {
		return false
	}
	return subtle.ConstantTimeCompare(argonKey(password, salt), want) == 1
}

// dummyHash is verified against when a username does not exist, so unknown
// users cost the same time as wrong passwords.
// It is computed on first use so starting the server costs no hash.
var dummyHash = sync.OnceValue(func() string {
	h, err := hashPassword("navidock-dummy-password")
	if err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return h
})
