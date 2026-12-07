package auth

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock is a settable time source shared by a test and its Service.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *fakeClock { return &fakeClock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func load(t *testing.T, dir string, clock *fakeClock) *Service {
	t.Helper()
	s, err := Load(dir, Options{Now: clock.Now, Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

// enabled returns a service with login on, user "admin"/"password1" and its
// session token.
func enabled(t *testing.T, dir string, clock *fakeClock) (*Service, string) {
	t.Helper()
	s := load(t, dir, clock)
	tok, err := s.Enable("10.0.0.1", "Admin", "password1", false)
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	return s, tok
}

func TestNoAuthFileMeansOff(t *testing.T) {
	s := load(t, t.TempDir(), newClock())
	if st := s.Settings(); st.Enabled || st.GuestView || st.HasUsers {
		t.Fatalf("settings = %+v, want all off", st)
	}
}

func TestEnableValidatesInput(t *testing.T) {
	for _, tc := range []struct {
		name, user, pw, field, code string
	}{
		{"empty user", "", "password1", "username", "invalid_username"},
		{"long user", strings.Repeat("a", 33), "password1", "username", "invalid_username"},
		{"bad char", "bob smith", "password1", "username", "invalid_username"},
		{"short pw", "bob", "1234567", "password", "password_too_short"},
		{"long pw", "bob", strings.Repeat("x", 257), "password", "password_too_long"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := load(t, t.TempDir(), newClock())
			_, err := s.Enable("10.0.0.1", tc.user, tc.pw, false)
			var ie *InputError
			if !errors.As(err, &ie) || ie.Field != tc.field || ie.Code != tc.code {
				t.Fatalf("err = %v, want %s/%s", err, tc.field, tc.code)
			}
			if s.Settings().Enabled {
				t.Fatal("login turned on despite invalid input")
			}
		})
	}
	// Multi-byte passwords count characters, not bytes.
	s := load(t, t.TempDir(), newClock())
	if _, err := s.Enable("10.0.0.1", "bob", strings.Repeat("ñ", 8), false); err != nil {
		t.Fatalf("8-character password refused: %v", err)
	}
}

func TestEnablePersistsAndReloads(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, tok := enabled(t, dir, clock)
	if user, ok := s.SessionUser(tok); !ok || user != "admin" {
		t.Fatalf("session user = %q %v, want admin (lowercased)", user, ok)
	}
	data, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "password1") || !strings.Contains(string(data), "$argon2id$") {
		t.Fatalf("auth.json must hold only the hash: %s", data)
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{"auth.json", "sessions.json"} {
			info, err := os.Stat(filepath.Join(dir, name))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("%s mode = %v (%v), want 0600", name, info.Mode().Perm(), err)
			}
		}
	}
	sessions, _ := os.ReadFile(filepath.Join(dir, "sessions.json"))
	if strings.Contains(string(sessions), tok) {
		t.Fatal("sessions.json holds the raw token")
	}

	r := load(t, dir, clock)
	if st := r.Settings(); !st.Enabled || !st.HasUsers {
		t.Fatalf("after reload settings = %+v", st)
	}
	if user, ok := r.SessionUser(tok); !ok || user != "admin" {
		t.Fatal("session lost on reload")
	}
}

func TestCorruptAuthFileIsAnError(t *testing.T) {
	for name, content := range map[string]string{
		"not json":      "{",
		"wrong version": `{"version":99,"enabled":false,"users":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir, Options{}); err == nil {
				t.Fatal("Load succeeded on a corrupt auth.json; login would silently be off")
			}
		})
	}
}

func TestCorruptSessionsFileSignsEveryoneOut(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	_, tok := enabled(t, dir, clock)
	if err := os.WriteFile(filepath.Join(dir, "sessions.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := load(t, dir, clock)
	if _, ok := s.SessionUser(tok); ok {
		t.Fatal("session accepted from a corrupt sessions file")
	}
}

func TestEnableWithExistingUsersNeedsTheirPassword(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, _ := enabled(t, dir, clock)
	if err := s.SetSettings(false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enable("10.0.0.1", "admin", "wrong-password", false); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want invalid credentials", err)
	}
	if _, err := s.Enable("10.0.0.1", "intruder", "password1", false); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("new user while users exist: err = %v, want invalid credentials", err)
	}
	if s.Settings().Enabled {
		t.Fatal("login on after failed enable")
	}
	tok, err := s.Enable("10.0.0.1", "ADMIN", "password1", true)
	if err != nil {
		t.Fatal(err)
	}
	if st := s.Settings(); !st.Enabled || !st.GuestView {
		t.Fatalf("settings = %+v", st)
	}
	if _, ok := s.SessionUser(tok); !ok {
		t.Fatal("no session after enable")
	}
}

func TestSessionExpiry(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []time.Duration // advance, then use the session
		alive bool
	}{
		{"used within a week", []time.Duration{6 * 24 * time.Hour}, true},
		{"idle over a week", []time.Duration{7*24*time.Hour + time.Minute}, false},
		{"used daily for 29 days", repeat(24*time.Hour, 29), true},
		{"used daily past 30 days", repeat(24*time.Hour, 31), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := newClock()
			s, tok := enabled(t, t.TempDir(), clock)
			ok := true
			for _, d := range tc.steps {
				clock.Advance(d)
				_, ok = s.SessionUser(tok)
			}
			if ok != tc.alive {
				t.Fatalf("alive = %v, want %v", ok, tc.alive)
			}
		})
	}
}

func repeat(d time.Duration, n int) []time.Duration {
	out := make([]time.Duration, n)
	for i := range out {
		out[i] = d
	}
	return out
}

func TestLastUsedSurvivesReload(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, tok := enabled(t, dir, clock)
	clock.Advance(6 * 24 * time.Hour)
	s.SessionUser(tok) // refreshes lastUsed; older than an hour on disk, so it is written
	clock.Advance(6 * 24 * time.Hour)
	if _, ok := load(t, dir, clock).SessionUser(tok); !ok {
		t.Fatal("refreshed session expired after reload: lastUsed was not saved")
	}
}

func TestLogoutAndUnknownTokens(t *testing.T) {
	s, tok := enabled(t, t.TempDir(), newClock())
	for _, bad := range []string{"", "x", strings.Repeat("A", 43)} {
		if _, ok := s.SessionUser(bad); ok {
			t.Fatalf("token %q accepted", bad)
		}
	}
	s.Logout(tok)
	s.Logout(tok) // idempotent
	if _, ok := s.SessionUser(tok); ok {
		t.Fatal("session alive after logout")
	}
}

func TestChangePassword(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, tok := enabled(t, dir, clock)
	other, err := s.Login("10.0.0.2", "admin", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChangePassword("10.0.0.1", "admin", "wrong-pass", "new-password", tok); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current: err = %v", err)
	}
	var ie *InputError
	if err := s.ChangePassword("10.0.0.1", "admin", "password1", "short", tok); !errors.As(err, &ie) || ie.Field != "new" {
		t.Fatalf("short new: err = %v, want InputError on field new", err)
	}
	if err := s.ChangePassword("10.0.0.1", "admin", "password1", "new-password", tok); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SessionUser(tok); !ok {
		t.Fatal("current session ended by own password change")
	}
	if _, ok := s.SessionUser(other); ok {
		t.Fatal("other session survived the password change")
	}
	r := load(t, dir, clock)
	if _, err := r.Login("10.0.0.3", "admin", "new-password"); err != nil {
		t.Fatalf("new password not saved: %v", err)
	}
}

func TestResetAuth(t *testing.T) {
	dir := t.TempDir()
	if existed, err := ResetAuth(dir); err != nil || existed {
		t.Fatalf("no auth.json: existed=%v err=%v", existed, err)
	}
	clock := newClock()
	_, tok := enabled(t, dir, clock)
	if existed, err := ResetAuth(dir); err != nil || !existed {
		t.Fatalf("existed=%v err=%v", existed, err)
	}
	s := load(t, dir, clock)
	if st := s.Settings(); st.Enabled || !st.HasUsers {
		t.Fatalf("after reset settings = %+v, want off with users kept", st)
	}
	if _, ok := s.SessionUser(tok); ok {
		t.Fatal("session survived reset")
	}
}

func TestTurningLoginOffEndsSessions(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, tok := enabled(t, dir, clock)
	if err := s.SetSettings(false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enable("10.0.0.1", "admin", "password1", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SessionUser(tok); ok {
		t.Fatal("a session from before login was turned off came back")
	}
	if err := s.SetSettings(true, false); err != nil {
		t.Fatalf("keeping login on: %v", err)
	}
	if err := s.SetSettings(false, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSettings(true, false); !errors.Is(err, ErrNotEnabled) {
		t.Fatalf("SetSettings(on) while off: err = %v, want ErrNotEnabled", err)
	}
}

func TestFailedWriteKeepsState(t *testing.T) {
	dir := t.TempDir()
	s := load(t, dir, newClock())
	s.dir = filepath.Join(dir, "missing") // every write now fails
	if _, err := s.Enable("10.0.0.1", "admin", "password1", false); err == nil {
		t.Fatal("Enable succeeded without writing auth.json")
	}
	if st := s.Settings(); st.Enabled || st.HasUsers {
		t.Fatalf("settings after a failed write = %+v, want unchanged", st)
	}
}

func TestSessionEndsWhenUserIsGone(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	_, tok := enabled(t, dir, clock)
	data, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	renamed := strings.Replace(string(data), `"name": "admin"`, `"name": "other"`, 1)
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(renamed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := load(t, dir, clock).SessionUser(tok); ok {
		t.Fatal("session of a user who no longer exists is still valid")
	}
}
