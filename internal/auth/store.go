package auth

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/atomicfile"
)

const (
	authFile     = "auth.json"
	sessionsFile = "sessions.json"
	fileVersion  = 1

	sessionIdle      = 7 * 24 * time.Hour
	sessionMaxAge    = 30 * 24 * time.Hour
	lastUsedSaveStep = time.Hour

	minPassword = 8
	maxPassword = 256
)

var (
	// ErrInvalidCredentials is returned for an unknown user or a wrong password.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrLoginDisabled is returned by Login while login is off.
	ErrLoginDisabled = errors.New("login is disabled")
	// ErrUnknownUser is returned when a named user does not exist.
	ErrUnknownUser = errors.New("unknown user")
)

// InputError is a rejected field, reported to the client as a 422 detail.
type InputError struct {
	Field, Code string
}

func (e *InputError) Error() string { return e.Field + ": " + e.Code }

// BlockedError is returned while the client IP is throttled.
type BlockedError struct {
	RetryAfter time.Duration
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("too many attempts, retry in %s", e.RetryAfter)
}

// Settings is the public auth state.
type Settings struct {
	Enabled   bool
	GuestView bool
	HasUsers  bool
}

// Options configures a Service.
type Options struct {
	// Now and Sleep default to the real clock; tests replace them.
	Now   func() time.Time
	Sleep func(time.Duration)
}

type user struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
	// OIDC is the provider identity linked to this user (M3e, ADR 0020).
	// Never changed in place: copyDoc shares it, so a change sets a new one.
	OIDC *Identity `json:"oidc,omitempty"`
}

type authDoc struct {
	Version   int    `json:"version"`
	Enabled   bool   `json:"enabled"`
	GuestView bool   `json:"guestView"`
	Users     []user `json:"users"`
}

type session struct {
	ID       string    `json:"id"` // hex SHA-256 of the token
	User     string    `json:"user"`
	Created  time.Time `json:"created"`
	LastUsed time.Time `json:"lastUsed"`
	saved    time.Time // LastUsed as last written to disk
}

type sessionsDoc struct {
	Version  int        `json:"version"`
	Sessions []*session `json:"sessions"`
}

// Service holds the auth state of one data directory. State lives in memory
// behind mu; every change is written atomically to auth.json/sessions.json.
type Service struct {
	dir      string
	now      func() time.Time
	sleep    func(time.Duration)
	throttle *throttle

	mu       sync.Mutex
	doc      authDoc
	sessions map[string]*session
}

// Load reads the auth state from dir. A missing auth.json means login off. A
// corrupt auth.json is an error (it must never silently turn login off); a
// corrupt sessions.json only signs everyone out.
func Load(dir string, opts Options) (*Service, error) {
	s := &Service{
		dir: dir, now: opts.Now, sleep: opts.Sleep,
		doc: authDoc{Version: fileVersion}, sessions: map[string]*session{},
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.sleep == nil {
		s.sleep = time.Sleep
	}
	s.throttle = newThrottle(s.now)
	doc, err := readAuth(dir)
	if err != nil {
		return nil, err
	}
	if doc != nil {
		s.doc = *doc
	}
	s.loadSessions()
	return s, nil
}

func readAuth(dir string) (*authDoc, error) {
	data, err := os.ReadFile(filepath.Join(dir, authFile)) //nolint:gosec // fixed name in the configured data dir
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc authDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", authFile, err)
	}
	if doc.Version != fileVersion {
		return nil, fmt.Errorf("%s: unsupported version %d", authFile, doc.Version)
	}
	return &doc, nil
}

func (s *Service) loadSessions() {
	data, err := os.ReadFile(filepath.Join(s.dir, sessionsFile)) //nolint:gosec // fixed name in the configured data dir
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var doc sessionsDoc
	if err == nil {
		err = json.Unmarshal(data, &doc)
	}
	if err == nil && doc.Version != fileVersion {
		err = fmt.Errorf("unsupported version %d", doc.Version)
	}
	if err != nil {
		slog.Warn("ignoring unreadable sessions file; everyone must sign in again", "file", sessionsFile, "err", err)
		return
	}
	for _, se := range doc.Sessions {
		if se != nil {
			se.saved = se.LastUsed
			s.sessions[se.ID] = se
		}
	}
}

// saveSessions is called with mu held.
func (s *Service) saveSessions() error {
	now := s.now()
	doc := sessionsDoc{Version: fileVersion, Sessions: []*session{}}
	for id, se := range s.sessions {
		if !s.alive(se, now) {
			delete(s.sessions, id)
			continue
		}
		se.saved = se.LastUsed
		doc.Sessions = append(doc.Sessions, se)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(filepath.Join(s.dir, sessionsFile), data)
}

// Settings returns the current public state.
func (s *Service) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Settings{Enabled: s.doc.Enabled, GuestView: s.doc.GuestView, HasUsers: len(s.doc.Users) > 0}
}

var usernameRE = regexp.MustCompile(`^[a-z0-9._-]{1,32}$`)

func normalizeUsername(name string) (string, error) {
	name = strings.ToLower(name)
	if !usernameRE.MatchString(name) {
		return "", &InputError{Field: "username", Code: "invalid_username"}
	}
	return name, nil
}

func checkPassword(field, pw string) error {
	switch n := utf8.RuneCountInString(pw); {
	case n < minPassword:
		return &InputError{Field: field, Code: "password_too_short"}
	case n > maxPassword:
		return &InputError{Field: field, Code: "password_too_long"}
	}
	return nil
}

func (s *Service) userIndex(name string) int {
	for i, u := range s.doc.Users {
		if u.Name == name {
			return i
		}
	}
	return -1
}

// checkCredentials verifies name/password with throttling and returns the
// normalized name. It never holds mu while hashing.
func (s *Service) checkCredentials(ip, name, password string) (string, error) {
	name = strings.ToLower(name)
	key := name // throttle key; invalid names share no per-user entry
	if !usernameRE.MatchString(name) {
		key = ""
	}
	if d := s.throttle.delay(key); d > 0 && key != "" {
		s.sleep(d)
	}
	done, err := s.throttle.begin(ip, key)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	hash, known := dummyHash, false
	if i := s.userIndex(name); i >= 0 {
		hash, known = s.doc.Users[i].Hash, true
	}
	s.mu.Unlock()
	ok, err := verifyPassword(password, hash)
	switch {
	case err != nil: // busy: the password was never checked
		done(attemptCancelled)
		return "", err
	case !ok || !known:
		done(attemptFailed)
		return "", ErrInvalidCredentials
	}
	done(attemptSucceeded)
	return name, nil
}

// Enable turns login on and returns a session token for the caller. With no
// users it creates the first one from name/password; otherwise they must be
// an existing user's credentials, so switching login back on (after
// -reset-auth) cannot lock the owner out.
func (s *Service) Enable(ip, name, password string, guestView bool) (string, error) {
	s.mu.Lock()
	hasUsers := len(s.doc.Users) > 0
	s.mu.Unlock()

	var newUser *user
	if hasUsers {
		var err error
		if name, err = s.checkCredentials(ip, name, password); err != nil {
			return "", err
		}
	} else {
		var err error
		if name, err = normalizeUsername(name); err != nil {
			return "", err
		}
		if err := checkPassword("password", password); err != nil {
			return "", err
		}
		hash, err := hashPassword(password)
		if err != nil {
			return "", err
		}
		newUser = &user{Name: name, Hash: hash}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.copyDoc()
	if newUser != nil {
		if len(next.Users) > 0 { // someone else created the first user meanwhile
			return "", ErrInvalidCredentials
		}
		next.Users = append(next.Users, *newUser)
	} else if s.userIndex(name) < 0 {
		return "", ErrInvalidCredentials
	}
	next.Enabled = true
	next.GuestView = guestView
	if err := s.commitAuth(next); err != nil {
		return "", err
	}
	return s.newSession(name)
}

// ErrNotEnabled is returned by SetSettings when asked to keep login on while
// it is off: turning it on needs Enable (a user and password).
var ErrNotEnabled = errors.New("auth: login is off; turning it on needs a user")

// SetSettings changes the on/off switch and guest view while login is on, or
// keeps it off. Turning login off ends every session, so an old browser
// cannot come back signed in when login is turned on again.
func (s *Service) SetSettings(enabled, guestView bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if enabled && !s.doc.Enabled {
		return ErrNotEnabled
	}
	next := s.copyDoc()
	next.Enabled = enabled
	next.GuestView = guestView
	if err := s.commitAuth(next); err != nil {
		return err
	}
	if !enabled && len(s.sessions) > 0 {
		clear(s.sessions)
		return s.saveSessions()
	}
	return nil
}

// copyDoc returns a copy of the auth document safe to change before
// commitAuth; called with mu held.
func (s *Service) copyDoc() authDoc {
	next := s.doc
	next.Users = slices.Clone(s.doc.Users)
	return next
}

// commitAuth writes next and only then makes it the current state, so a
// failed write leaves memory and disk the same; called with mu held.
func (s *Service) commitAuth(next authDoc) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFile(filepath.Join(s.dir, authFile), data); err != nil {
		return err
	}
	s.doc = next
	return nil
}

// Login checks credentials and returns a new session token.
func (s *Service) Login(ip, name, password string) (string, error) {
	if !s.Settings().Enabled {
		return "", ErrLoginDisabled
	}
	name, err := s.checkCredentials(ip, name, password)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.newSession(name)
}

// newSession is called with mu held.
func (s *Service) newSession(name string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	s.sessions[tokenID(token)] = &session{ID: tokenID(token), User: name, Created: now, LastUsed: now}
	if err := s.saveSessions(); err != nil {
		return "", err
	}
	return token, nil
}

func tokenID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// alive is called with mu held.
func (s *Service) alive(se *session, now time.Time) bool {
	return now.Sub(se.LastUsed) < sessionIdle && now.Sub(se.Created) < sessionMaxAge && s.userIndex(se.User) >= 0
}

// SessionUser returns the user of a valid session token and marks it used.
func (s *Service) SessionUser(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	id := tokenID(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	se := s.sessions[id]
	if se == nil {
		return "", false
	}
	now := s.now()
	if !s.alive(se, now) {
		delete(s.sessions, id)
		s.persistSessions()
		return "", false
	}
	se.LastUsed = now
	if now.Sub(se.saved) >= lastUsedSaveStep {
		s.persistSessions()
	}
	return se.User, true
}

// persistSessions saves sessions where a failure must not fail the request;
// the in-memory state stays authoritative until the next write.
func (s *Service) persistSessions() {
	if err := s.saveSessions(); err != nil {
		slog.Error("saving sessions", "err", err)
	}
}

// Logout ends the session of token, if any.
func (s *Service) Logout(token string) {
	id := tokenID(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[id]; ok {
		delete(s.sessions, id)
		s.persistSessions()
	}
}

// VerifyPassword checks name's current password with the login throttle,
// for actions that need proof beyond the session (linking single sign-on,
// #51 = A). It returns ErrInvalidCredentials or a *BlockedError like a login.
func (s *Service) VerifyPassword(ip, name, password string) error {
	_, err := s.checkCredentials(ip, name, password)
	return err
}

// ChangePassword sets a user's new password after checking the current one,
// and ends that user's sessions other than keepToken.
func (s *Service) ChangePassword(ip, name, current, next, keepToken string) error {
	if err := checkPassword("new", next); err != nil {
		return err
	}
	name, err := s.checkCredentials(ip, name, current)
	if err != nil {
		return err
	}
	hash, err := hashPassword(next)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.userIndex(name)
	if i < 0 {
		return ErrUnknownUser
	}
	doc := s.copyDoc()
	doc.Users[i].Hash = hash
	if err := s.commitAuth(doc); err != nil {
		return err
	}
	keep := tokenID(keepToken)
	for id, se := range s.sessions {
		if se.User == name && id != keep {
			delete(s.sessions, id)
		}
	}
	return s.saveSessions()
}

// ResetAuth turns login off in dir, keeps the users and removes every
// session (navidock -reset-auth). It reports whether auth.json existed. It
// must run while the server is stopped, or the server may overwrite it.
func ResetAuth(dir string) (bool, error) {
	doc, err := readAuth(dir)
	if err != nil || doc == nil {
		return false, err
	}
	doc.Enabled = false
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return true, err
	}
	if err := atomicfile.WriteFile(filepath.Join(dir, authFile), data); err != nil {
		return true, err
	}
	err = os.Remove(filepath.Join(dir, sessionsFile))
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return true, err
}
