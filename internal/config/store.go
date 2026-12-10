package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/juanfranem/navidock/internal/atomicfile"
	"github.com/juanfranem/navidock/internal/integration"
)

// FileName is the config file inside the data directory.
const FileName = "config.json"

// ErrStale means the caller's If-Match no longer matches the stored document.
var ErrStale = errors.New("config changed since it was read")

// ErrTooLarge means the stored (indented) document would exceed
// MaxDocumentBytes.
var ErrTooLarge = errors.New("config too large once stored")

// Store keeps the document in memory and persists every change atomically.
// Reads never touch the disk; writes are serialised by mu.
type Store struct {
	mu   sync.RWMutex
	path string
	body []byte
	etag string
	// settings are those of the stored document, for per-request use
	// (e.g. the CSP) without parsing body.
	settings Settings
	// embeds are the origins of the embed cards (CSP frame-src, ADR 0084).
	embeds []EmbedFrame

	// cat knows the integration card types; nil means none.
	cat *integration.Catalog
	// builtin are the integration ids in cat at Load: the built-ins, whose
	// cards are checked strictly; other "<id>.<name>" cards are external.
	builtin map[string]bool
	// builtinSet means builtin was given by WithBuiltinIDs.
	builtinSet bool

	// writeFile is a seam so tests can inject write failures.
	writeFile func(path string, data []byte) error
}

// Option configures Load.
type Option func(*Store)

// WithIntegrations lets the store accept and validate the card types of the
// catalog's current registry, read on every validation.
func WithIntegrations(cat *integration.Catalog) Option {
	return func(s *Store) { s.cat = cat }
}

// WithBuiltinIDs names the built-in integrations. Without it they are the
// integrations in the catalog at Load, which is wrong once installed plugins
// are loaded before the config: their cards would be checked as built-ins.
func WithBuiltinIDs(ids []string) Option {
	return func(s *Store) {
		s.builtin = make(map[string]bool, len(ids))
		for _, id := range ids {
			s.builtin[id] = true
		}
		s.builtinSet = true
	}
}

// Load opens (or, on first start, creates) dir/config.json. A file that
// cannot be read or validated is an error and is never overwritten.
func Load(dir string, opts ...Option) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("data dir %s: %w", dir, err)
	}
	s := &Store{path: filepath.Join(dir, FileName), writeFile: atomicfile.WriteFile}
	for _, o := range opts {
		o(s)
	}
	if !s.builtinSet {
		s.builtin = builtinIDs(s.cat.Current())
	}

	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		body, err := marshal(Document{Version: CurrentVersion}, s.types())
		if err != nil {
			return nil, err
		}
		if err := s.writeFile(s.path, body); err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", s.path, err)
		}
		s.set(body, Document{})
		return s, nil
	case err != nil:
		return nil, fmt.Errorf("cannot read %s: %w", s.path, err)
	}

	version, err := fileVersion(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	doc, err := Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	if problems := validate(doc, s.types()); len(problems) > 0 {
		return nil, fmt.Errorf("%s: %w", s.path, &ValidationError{Problems: problems})
	}
	// Serve the canonical form (validated values only), not the raw file.
	body, err := marshal(doc, s.types())
	if err != nil {
		return nil, err
	}
	// Fail now, not on the first save, if the dir became read-only
	// (e.g. a restored Unraid share owned by another user).
	if err := probeWritable(dir); err != nil {
		return nil, fmt.Errorf("cannot write data dir %s: %w", dir, err)
	}
	if version < CurrentVersion {
		// Keep the old file as config.v<N>.bak, then store the migrated one.
		bak := filepath.Join(dir, fmt.Sprintf("config.v%d.bak", version))
		if err := s.writeFile(bak, data); err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", bak, err)
		}
		if err := s.writeFile(s.path, body); err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", s.path, err)
		}
	}
	s.set(body, doc)
	return s, nil
}

func probeWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return err
	}
	_ = f.Close()
	return os.Remove(f.Name())
}

// Get returns the stored document bytes and their ETag.
func (s *Store) Get() (body []byte, etag string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.body, s.etag
}

// Replace stores doc if ifMatch equals the current ETag. It returns
// ErrStale, a *ValidationError, ErrTooLarge, or a write error; on any error the stored
// document (memory and disk) is unchanged.
func (s *Store) Replace(ifMatch string, doc Document) (body []byte, etag string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ifMatch != s.etag {
		return nil, "", ErrStale
	}
	if problems := validate(doc, s.types()); len(problems) > 0 {
		return nil, "", &ValidationError{Problems: problems}
	}
	body, err = marshal(doc, s.types())
	if err != nil {
		return nil, "", err
	}
	if len(body) > MaxDocumentBytes {
		return nil, "", ErrTooLarge
	}
	if err := s.writeFile(s.path+".bak", s.body); err != nil {
		return nil, "", err
	}
	if err := s.writeFile(s.path, body); err != nil {
		return nil, "", err
	}
	s.set(body, doc)
	return s.body, s.etag, nil
}

// types reads the catalog: a swap applies to the next validation.
func (s *Store) types() integrationTypes {
	return integrationTypes{reg: s.cat.Current(), builtin: s.builtin}
}

func (s *Store) set(body []byte, doc Document) {
	s.settings = doc.Settings
	s.embeds = embedFrames(doc)
	sum := sha256.Sum256(body)
	s.body = body
	s.etag = `"` + hex.EncodeToString(sum[:])[:16] + `"`
}

// EmbedFrames returns the distinct origins of the stored embed cards. The
// slice is never modified after it is stored, so callers must not either.
func (s *Store) EmbedFrames() []EmbedFrame {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.embeds
}

// Settings returns the settings of the stored document.
func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}
