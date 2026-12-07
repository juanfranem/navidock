package auth

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testIss = "https://idp.example"

var ana = Identity{Iss: testIss, Sub: "248289761001"}

func TestLinkOIDCPersistsAndSignsIn(t *testing.T) {
	dir := t.TempDir()
	clock := newClock()
	s, _ := enabled(t, dir, clock)
	if _, err := s.LoginOIDC(ana); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("unlinked LoginOIDC err = %v, want ErrNotLinked", err)
	}
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatal(err)
	}
	s = load(t, dir, clock) // the link survives a reload
	if !s.Linked("admin", testIss) {
		t.Fatal("admin is not linked after a reload")
	}
	if s.Linked("admin", "https://other.example") {
		t.Fatal("a link to another issuer is reported for this one")
	}
	tok, err := s.LoginOIDC(ana)
	if err != nil {
		t.Fatal(err)
	}
	if name, ok := s.SessionUser(tok); !ok || name != "admin" {
		t.Fatalf("SSO session user = %q %v", name, ok)
	}
}

func TestLinkOIDCRules(t *testing.T) {
	s, _ := enabled(t, t.TempDir(), newClock())
	if _, err := s.AddUser("bob", "password2"); err != nil {
		t.Fatal(err)
	}
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatal(err)
	}
	if err := s.LinkOIDC("bob", ana); !errors.Is(err, ErrAlreadyLinked) {
		t.Fatalf("second user err = %v, want ErrAlreadyLinked", err)
	}
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatalf("linking the same identity again: %v", err)
	}
	other := Identity{Iss: testIss, Sub: "other"}
	if err := s.LinkOIDC("admin", other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginOIDC(ana); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("replaced link still signs in: %v", err)
	}
	if err := s.LinkOIDC("bob", ana); err != nil {
		t.Fatalf("identity freed by the replacement: %v", err)
	}
	if err := s.LinkOIDC("nobody", Identity{Iss: testIss, Sub: "x"}); !errors.Is(err, ErrUnknownUser) {
		t.Fatalf("unknown user err = %v", err)
	}
	// A link whose issuer differs never matches.
	if _, err := s.LoginOIDC(Identity{Iss: "https://evil.example", Sub: ana.Sub}); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("other issuer err = %v, want ErrNotLinked", err)
	}
	if err := s.UnlinkOIDC("bob", ""); err != nil {
		t.Fatal(err)
	}
	if s.Linked("bob", testIss) {
		t.Fatal("bob still linked after unlink")
	}
	if _, err := s.LoginOIDC(ana); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("unlinked identity signs in: %v", err)
	}
}

func TestDeleteUserRemovesTheLink(t *testing.T) {
	s, _ := enabled(t, t.TempDir(), newClock())
	if _, err := s.AddUser("bob", "password2"); err != nil {
		t.Fatal(err)
	}
	if err := s.LinkOIDC("bob", ana); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser("bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginOIDC(ana); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("deleted user's identity err = %v", err)
	}
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatalf("identity of a deleted user cannot be linked again: %v", err)
	}
}

func TestLoginOIDCNeedsLoginOn(t *testing.T) {
	s, _ := enabled(t, t.TempDir(), newClock())
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSettings(false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginOIDC(ana); !errors.Is(err, ErrLoginDisabled) {
		t.Fatalf("err = %v, want ErrLoginDisabled", err)
	}
}

func TestFailedLinkWriteChangesNothing(t *testing.T) {
	dir := t.TempDir()
	s, _ := enabled(t, dir, newClock())
	s.dir = filepath.Join(dir, "missing")
	if err := s.LinkOIDC("admin", ana); err == nil {
		t.Fatal("LinkOIDC succeeded without writing auth.json")
	}
	if s.Linked("admin", testIss) {
		t.Fatal("link took effect although the write failed")
	}
}

func TestFileWithoutLinksIsUnchanged(t *testing.T) {
	dir := t.TempDir()
	enabled(t, dir, newClock())
	data, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "oidc") {
		t.Fatalf("auth.json without links mentions oidc:\n%s", data)
	}
}

func TestResetPasswordClearsTheLink(t *testing.T) {
	s, adminTok := enabled(t, t.TempDir(), newClock())
	if _, err := s.AddUser("bob", "password2"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"admin", "bob"} {
		if err := s.LinkOIDC(name, Identity{Iss: testIss, Sub: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetPassword("bob", "password3"); err != nil {
		t.Fatal(err)
	}
	if s.HasLink("bob") {
		t.Fatal("a password reset kept bob's link")
	}
	if err := s.ChangePassword("10.0.0.1", "admin", "password1", "password4", adminTok); err != nil {
		t.Fatal(err)
	}
	if !s.HasLink("admin") {
		t.Fatal("changing your own password removed your link")
	}
}

func TestUnlinkEndsSessions(t *testing.T) {
	clock := newClock()
	s, adminTok := enabled(t, t.TempDir(), clock)
	other, err := s.Login("10.0.0.1", "admin", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatal(err)
	}
	if err := s.UnlinkOIDC("admin", adminTok); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SessionUser(adminTok); !ok {
		t.Fatal("the caller's own session ended")
	}
	if _, ok := s.SessionUser(other); ok {
		t.Fatal("another session of the unlinked user survived")
	}
	// Unlinking someone else (no session kept) ends all of theirs.
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatal(err)
	}
	if err := s.UnlinkOIDC("admin", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SessionUser(adminTok); ok {
		t.Fatal("session survived an unlink by another user")
	}
}

func TestFailedUnlinkWriteKeepsSessions(t *testing.T) {
	dir := t.TempDir()
	s, tok := enabled(t, dir, newClock())
	if err := s.LinkOIDC("admin", ana); err != nil {
		t.Fatal(err)
	}
	s.dir = filepath.Join(dir, "missing")
	if err := s.UnlinkOIDC("admin", ""); err == nil {
		t.Fatal("UnlinkOIDC succeeded without writing")
	}
	if _, ok := s.SessionUser(tok); !ok || !s.HasLink("admin") {
		t.Fatal("a failed unlink changed state")
	}
}

func TestHasLinkSeesAnyIssuer(t *testing.T) {
	s, _ := enabled(t, t.TempDir(), newClock())
	if s.HasLink("admin") || s.HasLink("nobody") {
		t.Fatal("HasLink without a link")
	}
	if err := s.LinkOIDC("admin", Identity{Iss: "https://old.example", Sub: "x"}); err != nil {
		t.Fatal(err)
	}
	if !s.HasLink("admin") {
		t.Fatal("a link to another issuer is hidden")
	}
}
