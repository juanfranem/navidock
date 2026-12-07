package auth

import (
	"errors"
	"strings"
)

// Linked provider identities (M3e, ADR 0020 Q2 = C): a signed-in local user
// links one identity (iss+sub); only linked identities can sign in.

var (
	// ErrNotLinked means no user is linked to the identity.
	ErrNotLinked = errors.New("auth: identity not linked to a user")
	// ErrAlreadyLinked means the identity is linked to another user.
	ErrAlreadyLinked = errors.New("auth: identity linked to another user")
)

// linkedIndex is the user linked to id, or -1; called with mu held.
func (s *Service) linkedIndex(id Identity) int {
	for i, u := range s.doc.Users {
		if u.OIDC != nil && *u.OIDC == id {
			return i
		}
	}
	return -1
}

// LinkOIDC links id to the user name, replacing that user's previous link.
// The change is written before it takes effect.
func (s *Service) LinkOIDC(name string, id Identity) error {
	name = strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.userIndex(name)
	if i < 0 {
		return ErrUnknownUser
	}
	if j := s.linkedIndex(id); j >= 0 && j != i {
		return ErrAlreadyLinked
	}
	next := s.copyDoc()
	next.Users[i].OIDC = &id
	return s.commitAuth(next)
}

// UnlinkOIDC removes the user's link, if any, and ends that user's sessions
// but the one with the token keep (the caller's own, when unlinking
// themselves; empty when another user unlinks them): a session may have
// come from the provider. As in SetPassword, sessions end before the link
// change is written.
func (s *Service) UnlinkOIDC(name, keep string) error {
	name = strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.userIndex(name)
	if i < 0 {
		return ErrUnknownUser
	}
	if s.doc.Users[i].OIDC == nil {
		return nil
	}
	if err := s.endSessionsOf(name, keep); err != nil {
		return err
	}
	next := s.copyDoc()
	next.Users[i].OIDC = nil
	return s.commitAuth(next)
}

// HasLink reports whether the user has a stored link to any issuer, so
// other users can see and remove it (also one left from an earlier
// provider).
func (s *Service) HasLink(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.userIndex(strings.ToLower(name))
	return i >= 0 && s.doc.Users[i].OIDC != nil
}

// Linked reports whether the user has a link to issuer: a link to another
// issuer (the provider was reconfigured) does not count.
func (s *Service) Linked(name, issuer string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.userIndex(strings.ToLower(name))
	return i >= 0 && s.doc.Users[i].OIDC != nil && s.doc.Users[i].OIDC.Iss == issuer
}

// LoginOIDC returns a new ordinary session for the user linked to a verified
// identity.
func (s *Service) LoginOIDC(id Identity) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.doc.Enabled {
		return "", ErrLoginDisabled
	}
	i := s.linkedIndex(id)
	if i < 0 {
		return "", ErrNotLinked
	}
	return s.newSession(s.doc.Users[i].Name)
}
