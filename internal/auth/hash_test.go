package auth

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	h, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=7168,t=5,p=1$") {
		t.Fatalf("hash = %q, want argon2id PHC with the OWASP low-memory profile", h)
	}
	parts := strings.Split(h, "$")
	if len(parts) != 6 || len(parts[4]) != 22 || len(parts[5]) != 43 {
		t.Fatalf("hash = %q, want 16-byte salt and 32-byte key in raw base64", h)
	}
	h2, _ := hashPassword("correct horse")
	if h2 == h {
		t.Fatal("two hashes of the same password are equal: salt is not random")
	}
	for _, tc := range []struct {
		name, password, hash string
		want                 bool
	}{
		{"right", "correct horse", h, true},
		{"wrong", "correct horsE", h, false},
		{"empty", "", h, false},
		{"malformed", "correct horse", "$argon2id$v=19$m=7168", false},
		{"bad base64", "correct horse", "$argon2id$v=19$m=7168,t=5,p=1$!!$!!", false},
		{"other algo", "correct horse", "$2a$12$abcdefghijklmnopqrstuv", false},
		{"huge params", "correct horse", "$argon2id$v=19$m=99999999,t=5,p=1$" + parts[4] + "$" + parts[5], false},
		{"garbage", "correct horse", "nonsense", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := verifyPassword(tc.password, tc.hash); got != tc.want || err != nil {
				t.Errorf("verify = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

func TestHashOneAtATime(t *testing.T) {
	var running, peak atomic.Int32
	hashHook = func() func() {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		return func() { running.Add(-1) }
	}
	t.Cleanup(func() { hashHook = nil })
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = hashPassword("pw-123456") })
	}
	wg.Wait()
	if peak.Load() != 1 {
		t.Fatalf("peak concurrent hashes = %d, want 1", peak.Load())
	}
}
