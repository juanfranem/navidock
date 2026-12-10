package background

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"

	"github.com/juanfranem/navidock/internal/atomicfile"
)

// Store keeps the one picture at <data>/background. Only its type and version
// are held in memory; the bytes stay on disk.
type Store struct {
	path string

	mu   sync.Mutex
	info Info
	has  bool
}

// Open reads the stored picture once, if any. A file that fails the checks is
// ignored with a warning (and kept), so a hand-edited data directory never
// stops the server.
func Open(dataDir string) (*Store, error) {
	s := &Store{path: filepath.Join(dataDir, "background")}
	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	info, err := Check(data)
	// The bytes were only read to check them (data is not used again, so the
	// collector may free it): hand the pages back now, so idle memory does not
	// carry a few MB for a picture that is served from disk.
	debug.FreeOSMemory()
	if err != nil {
		slog.Warn("ignoring the background picture", "path", s.path, "err", err)
		return s, nil
	}
	s.info, s.has = info, true
	return s, nil
}

// Path is the picture file, for serving.
func (s *Store) Path() string { return s.path }

// Current reports the stored picture, if any.
func (s *Store) Current() (Info, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info, s.has
}

// Read returns the stored picture's bytes and the info that matches them,
// both taken under the lock so a concurrent Put cannot pair new bytes with an
// old type or version. The file is closed before Read returns: on Windows an
// open file would make a later Put or Delete fail.
func (s *Store) Read() (Info, []byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.has {
		return Info{}, nil, false, nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return Info{}, nil, false, err
	}
	return s.info, data, true, nil
}

// Put checks data and stores it over any earlier picture.
func (s *Store) Put(data []byte) (Info, error) {
	info, err := Check(data)
	if err != nil {
		return Info{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := atomicfile.WriteFile(s.path, data); err != nil {
		return Info{}, err
	}
	s.info, s.has = info, true
	return info, nil
}

// Delete removes the picture; it is a no-op when there is none.
func (s *Store) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.info, s.has = Info{}, false
	return nil
}
