package auth

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestUsersNeedLoginOn(t *testing.T) {
	s := load(t, t.TempDir(), newClock())
	if _, err := s.Users(); !errors.Is(err, ErrLoginDisabled) {
		t.Fatalf("Users: err = %v, want ErrLoginDisabled", err)
	}
	if _, err := s.AddUser("bob", "password2"); !errors.Is(err, ErrLoginDisabled) {
		t.Fatalf("AddUser: err = %v", err)
	}
	if err := s.DeleteUser("bob"); !errors.Is(err, ErrLoginDisabled) {
		t.Fatalf("DeleteUser: err = %v", err)
	}
	if err := s.SetPassword("bob", "password2"); !errors.Is(err, ErrLoginDisabled) {
		t.Fatalf("SetPassword: err = %v", err)
	}
}

func TestAddUser(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, _ := enabled(t, dir, clock)
	name, err := s.AddUser("Bob", "password2")
	if err != nil || name != "bob" {
		t.Fatalf("AddUser = %q, %v", name, err)
	}
	for _, tc := range []struct {
		user, pw, field, code string
	}{
		{"BOB", "password2", "username", "username_taken"},
		{"bob smith", "password2", "username", "invalid_username"},
		{"carol", "short", "password", "password_too_short"},
		{"carol", strings.Repeat("x", 257), "password", "password_too_long"},
	} {
		var ie *InputError
		if _, err := s.AddUser(tc.user, tc.pw); !errors.As(err, &ie) || ie.Field != tc.field || ie.Code != tc.code {
			t.Fatalf("AddUser(%q): err = %v, want %s/%s", tc.user, err, tc.field, tc.code)
		}
	}
	r := load(t, dir, clock)
	if got, _ := r.Users(); !slices.Equal(got, []string{"admin", "bob"}) {
		t.Fatalf("Users after reload = %v", got)
	}
	if _, err := r.Login("10.0.0.2", "bob", "password2"); err != nil {
		t.Fatalf("new user cannot sign in: %v", err)
	}
}

func TestDeleteUser(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, adminTok := enabled(t, dir, clock)
	if _, err := s.AddUser("bob", "password2"); err != nil {
		t.Fatal(err)
	}
	bobTok, err := s.Login("10.0.0.2", "bob", "password2")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser("nobody"); !errors.Is(err, ErrUnknownUser) {
		t.Fatalf("unknown: err = %v", err)
	}
	if err := s.DeleteUser("BOB"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SessionUser(bobTok); ok {
		t.Fatal("deleted user's session still works")
	}
	if _, ok := load(t, dir, clock).SessionUser(bobTok); ok {
		t.Fatal("deleted user's session came back after reload")
	}
	if err := s.DeleteUser("admin"); !errors.Is(err, ErrLastUser) {
		t.Fatalf("last user: err = %v, want ErrLastUser", err)
	}
	if _, ok := s.SessionUser(adminTok); !ok {
		t.Fatal("admin session ended")
	}
}

func TestSetPasswordEndsSessions(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, _ := enabled(t, dir, clock)
	if _, err := s.AddUser("bob", "password2"); err != nil {
		t.Fatal(err)
	}
	bobTok, err := s.Login("10.0.0.2", "bob", "password2")
	if err != nil {
		t.Fatal(err)
	}
	var ie *InputError
	if err := s.SetPassword("bob", "short"); !errors.As(err, &ie) || ie.Field != "new" {
		t.Fatalf("short: err = %v", err)
	}
	if err := s.SetPassword("nobody", "password3"); !errors.Is(err, ErrUnknownUser) {
		t.Fatalf("unknown: err = %v", err)
	}
	if err := s.SetPassword("Bob", "password3"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SessionUser(bobTok); ok {
		t.Fatal("session survived the reset")
	}
	r := load(t, dir, clock)
	if _, err := r.Login("10.0.0.3", "bob", "password2"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password: err = %v", err)
	}
	if _, err := r.Login("10.0.0.3", "bob", "password3"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}

func TestUserChangesFailWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	s, _ := enabled(t, dir, newClock())
	if _, err := s.AddUser("bob", "password2"); err != nil {
		t.Fatal(err)
	}
	s.dir = filepath.Join(dir, "missing") // every write now fails
	if _, err := s.AddUser("carol", "password3"); err == nil {
		t.Fatal("AddUser succeeded without writing")
	}
	if err := s.DeleteUser("bob"); err == nil {
		t.Fatal("DeleteUser succeeded without writing")
	}
	if err := s.SetPassword("bob", "password3"); err == nil {
		t.Fatal("SetPassword succeeded without writing")
	}
	s.dir = dir
	if got, _ := s.Users(); !slices.Equal(got, []string{"admin", "bob"}) {
		t.Fatalf("Users = %v, want unchanged", got)
	}
	if _, err := s.Login("10.0.0.2", "bob", "password2"); err != nil {
		t.Fatalf("bob's password changed: %v", err)
	}
}
