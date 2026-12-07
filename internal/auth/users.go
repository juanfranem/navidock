package auth

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// ErrLastUser is returned when deleting the only user: login on must always
// leave someone who can sign in (ADR 0012).
var ErrLastUser = errors.New("auth: cannot delete the last user")

// Users returns the user names in file order. User management needs login
// on (M3c spec): while it is off, Enable must keep asking for an existing
// user's password.
func (s *Service) Users() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.doc.Enabled {
		return nil, ErrLoginDisabled
	}
	names := make([]string, len(s.doc.Users))
	for i, u := range s.doc.Users {
		names[i] = u.Name
	}
	return names, nil
}

// AddUser creates a user and returns the normalized name.
func (s *Service) AddUser(name, password string) (string, error) {
	if !s.Settings().Enabled {
		return "", ErrLoginDisabled
	}
	name, err := normalizeUsername(name)
	if err != nil {
		return "", err
	}
	if err := checkPassword("password", password); err != nil {
		return "", err
	}
	hash, err := hashPassword(password) // outside the lock: it is slow
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.doc.Enabled {
		return "", ErrLoginDisabled
	}
	if s.userIndex(name) >= 0 {
		return "", &InputError{Field: "username", Code: "username_taken"}
	}
	next := s.copyDoc()
	next.Users = append(next.Users, user{Name: name, Hash: hash})
	if err := s.commitAuth(next); err != nil {
		return "", err
	}
	return name, nil
}

// DeleteUser removes a user other than the last one and ends their sessions.
func (s *Service) DeleteUser(name string) error {
	name = strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.doc.Enabled {
		return ErrLoginDisabled
	}
	i := s.userIndex(name)
	if i < 0 {
		return ErrUnknownUser
	}
	if len(s.doc.Users) == 1 {
		return ErrLastUser
	}
	if err := s.endSessionsOf(name, ""); err != nil {
		return err
	}
	next := s.copyDoc()
	next.Users = slices.Delete(next.Users, i, i+1)
	return s.commitAuth(next)
}

// SetPassword sets another user's password without the current one (any
// signed-in user may, ADR 0013 Q1), ends all of that user's sessions and
// removes their single sign-on link: a reset is account recovery, and a
// link left behind would still let its provider account in.
func (s *Service) SetPassword(name, password string) error {
	if !s.Settings().Enabled {
		return ErrLoginDisabled
	}
	if err := checkPassword("new", password); err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	name = strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.doc.Enabled {
		return ErrLoginDisabled
	}
	i := s.userIndex(name)
	if i < 0 {
		return ErrUnknownUser
	}
	if err := s.endSessionsOf(name, ""); err != nil {
		return err
	}
	next := s.copyDoc()
	next.Users[i].Hash = hash
	next.Users[i].OIDC = nil
	return s.commitAuth(next)
}

// endSessionsOf removes every session of name but the one with the token
// keep (none when empty) and saves the rest; called
// with mu held, before the user change is written, so a restart can never
// bring back a session the change ended. A failed write keeps the sessions
// (nothing changed); if the user change then fails, those sessions stay
// ended, which only signs that user out.
func (s *Service) endSessionsOf(name, keep string) error {
	keepID := ""
	if keep != "" {
		keepID = tokenID(keep)
	}
	removed := map[string]*session{}
	for id, se := range s.sessions {
		if se.User == name && id != keepID {
			removed[id] = se
			delete(s.sessions, id)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	if err := s.saveSessions(); err != nil {
		maps.Copy(s.sessions, removed)
		return err
	}
	return nil
}
