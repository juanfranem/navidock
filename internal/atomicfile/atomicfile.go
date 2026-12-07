// Package atomicfile writes files in the data directory so that readers see
// either the old or the new content, never a partial file.
package atomicfile

import (
	"os"
	"path/filepath"
	"runtime"
)

// WriteFile writes data to a temp file next to path (mode 0600), syncs it and
// renames it over path. On error no temp file is left behind.
func WriteFile(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	// CreateTemp creates the file with mode 0600, which the rename keeps.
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
