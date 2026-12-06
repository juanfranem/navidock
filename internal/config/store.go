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
	"runtime"
	"sync"
)

// FileName is the config file inside the data directory.
const FileName = "config.json"

// ErrStale means the caller's If-Match no longer matches the stored document.
var ErrStale = errors.New("config changed since it was read")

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

	// writeFile is a seam so tests can inject write failures.
	writeFile func(path string, data []byte) error
}

// Load opens (or, on first start, creates) dir/config.json. A file that
// cannot be read or validated is an error and is never overwritten.
func Load(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("data dir %s: %w", dir, err)
	}
	s := &Store{path: filepath.Join(dir, FileName), writeFile: atomicWriteFile}

	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		body, err := marshal(Document{Version: CurrentVersion})
		if err != nil {
			return nil, err
		}
		if err := s.writeFile(s.path, body); err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", s.path, err)
		}
		s.set(body, Settings{})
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
	if problems := Validate(doc); len(problems) > 0 {
		return nil, fmt.Errorf("%s: %w", s.path, &ValidationError{Problems: problems})
	}
	// Serve the canonical form (validated values only), not the raw file.
	body, err := marshal(doc)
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
	s.set(body, doc.Settings)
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
// ErrStale, a *ValidationError, or a write error; on any error the stored
// document (memory and disk) is unchanged.
func (s *Store) Replace(ifMatch string, doc Document) (body []byte, etag string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ifMatch != s.etag {
		return nil, "", ErrStale
	}
	if problems := Validate(doc); len(problems) > 0 {
		return nil, "", &ValidationError{Problems: problems}
	}
	body, err = marshal(doc)
	if err != nil {
		return nil, "", err
	}
	if err := s.writeFile(s.path+".bak", s.body); err != nil {
		return nil, "", err
	}
	if err := s.writeFile(s.path, body); err != nil {
		return nil, "", err
	}
	s.set(body, doc.Settings)
	return s.body, s.etag, nil
}

func (s *Store) set(body []byte, settings Settings) {
	s.settings = settings
	sum := sha256.Sum256(body)
	s.body = body
	s.etag = `"` + hex.EncodeToString(sum[:])[:16] + `"`
}

// atomicWriteFile writes data to a temp file next to path, syncs it and
// renames it over path, so readers see either the old or the new file.
func atomicWriteFile(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name()) //nolint:gosec // temp file we created in the data dir
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), path); err != nil { //nolint:gosec // both paths are inside the configured data dir
		return err
	}
	syncDir(dir)
	return nil
}

// syncDir makes the rename durable; best effort, not supported on Windows.
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	if d, err := os.Open(dir); err == nil { //nolint:gosec // dir is the configured data dir
		_ = d.Sync()
		_ = d.Close()
	}
}

// Settings returns the settings of the stored document.
func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}
