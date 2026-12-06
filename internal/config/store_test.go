package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestLoadCreatesDefault(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "data")
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	body, etag := s.Get()
	onDisk, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, onDisk) {
		t.Fatalf("memory %q != disk %q", body, onDisk)
	}
	doc, err := Decode(bytes.NewReader(body))
	if err != nil || doc.Version != CurrentVersion || len(doc.Boards) != 0 {
		t.Fatalf("default doc = %+v, %v", doc, err)
	}
	if !strings.Contains(string(body), `"boards": []`) {
		t.Fatalf("default boards must serialise as [], got %s", body)
	}
	if len(etag) != 18 || etag[0] != '"' || etag[17] != '"' {
		t.Fatalf("etag = %q, want quoted 16 hex chars", etag)
	}
}

func TestLoadUnwritableDir(t *testing.T) {
	// A regular file where the data dir should be: cannot be created on any OS.
	parent := t.TempDir()
	blocker := filepath.Join(parent, "data")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(blocker); err == nil || !strings.Contains(err.Error(), blocker) {
		t.Fatalf("err = %v, want it to name %s", err, blocker)
	}
}

func TestLoadRejectsBadFileWithoutTouchingIt(t *testing.T) {
	tests := []struct{ name, content, wantInErr string }{
		{"invalid json", `{"version":1,`, "invalid_json"},
		{"invalid document", `{"version":1,"boards":[{"id":"b","slug":"Bad Slug","title":"B","sections":[]}]}`, "boards[0].slug"},
		{"unsupported version", `{"version":99,"boards":[]}`, "unsupported_version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, FileName)
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tt.wantInErr) {
				t.Fatalf("err = %v, want it to name %s and %s", err, path, tt.wantInErr)
			}
			got, _ := os.ReadFile(path)
			if string(got) != tt.content {
				t.Fatalf("file was modified: %q", got)
			}
		})
	}
}

func TestReplace(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	before, etag := s.Get()

	if _, _, err := s.Replace(`"stale"`, validDoc()); !errors.Is(err, ErrStale) {
		t.Fatalf("stale If-Match: err = %v, want ErrStale", err)
	}

	body, newEtag, err := s.Replace(etag, validDoc())
	if err != nil {
		t.Fatal(err)
	}
	if newEtag == etag {
		t.Fatal("etag did not change")
	}
	if got, gotEtag := s.Get(); !bytes.Equal(got, body) || gotEtag != newEtag {
		t.Fatal("Get does not return the replaced document")
	}

	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, gotEtag := reloaded.Get(); !bytes.Equal(got, body) || gotEtag != newEtag {
		t.Fatal("reloaded store differs from the replaced document")
	}
	bak, err := os.ReadFile(filepath.Join(dir, FileName+".bak"))
	if err != nil || !bytes.Equal(bak, before) {
		t.Fatalf(".bak = %q, %v; want previous bytes %q", bak, err, before)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestReplaceRejectsInvalidDocument(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	bad := validDoc()
	bad.Boards[0].Slug = "Nope Nope"
	var ve *ValidationError
	if _, _, err := s.Replace(etag, bad); !errors.As(err, &ve) || len(ve.Problems) == 0 {
		t.Fatalf("err = %v, want ValidationError", err)
	}
}

func TestReplaceWriteFailureKeepsState(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	before, etag := s.Get()
	boom := errors.New("disk full")
	s.writeFile = func(path string, data []byte) error {
		if filepath.Base(path) == FileName {
			return boom
		}
		return atomicWriteFile(path, data)
	}
	if _, _, err := s.Replace(etag, validDoc()); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if got, gotEtag := s.Get(); !bytes.Equal(got, before) || gotEtag != etag {
		t.Fatal("in-memory state changed after a failed write")
	}
	onDisk, _ := os.ReadFile(filepath.Join(dir, FileName))
	if !bytes.Equal(onDisk, before) {
		t.Fatal("config.json changed after a failed write")
	}
}

func TestAtomicWriteFileCleansUpOnFailure(t *testing.T) {
	dir := t.TempDir()
	// Renaming a file over a non-empty directory fails on every OS.
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicWriteFile(target, []byte("x")); err == nil {
		t.Fatal("want error")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestConcurrentReplace(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	const n = 8
	var wg sync.WaitGroup
	results := make(chan error, n)
	for range n {
		wg.Go(func() {
			_, _, err := s.Replace(etag, validDoc())
			results <- err
		})
		wg.Go(func() {
			body, _ := s.Get()
			if _, err := Decode(bytes.NewReader(body)); err != nil {
				t.Errorf("partial document observed: %v", err)
			}
		})
	}
	wg.Wait()
	close(results)
	ok, stale := 0, 0
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrStale):
			stale++
		default:
			t.Fatalf("unexpected error %v", err)
		}
	}
	if ok != 1 || stale != n-1 {
		t.Fatalf("ok = %d, stale = %d", ok, stale)
	}
}

func TestReplaceStoresOnlyValidatedOptions(t *testing.T) {
	// encoding/json matches keys case-insensitively and the last one wins, so
	// "url" + "URL" validates "URL" while a browser would read "url". Only the
	// validated values may be stored.
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	doc := validDoc()
	doc.Boards[0].Sections[0].Cards[0].Options = json.RawMessage(
		`{"label":"x","url":"javascript:alert(1)","URL":"https://ok.example"}`)
	body, _, err := s.Replace(etag, doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(body)), "javascript") {
		t.Fatalf("unvalidated value stored: %s", body)
	}
	if !strings.Contains(string(body), `"url": "https://ok.example"`) {
		t.Fatalf("validated url missing: %s", body)
	}
}

func TestLoadServesCanonicalDocument(t *testing.T) {
	dir := t.TempDir()
	raw := `{"version":1,"boards":[{"id":"b","slug":"b","title":"B","sections":[{"id":"s","title":"","span":1,"cards":[` +
		`{"id":"c","type":"link","w":1,"h":1,"options":{"label":"x","url":"javascript:alert(1)","URL":"https://ok.example"}}]}]}]}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Get(); strings.Contains(string(body), "javascript") {
		t.Fatalf("unvalidated value served: %s", body)
	}
}

func TestLoadFailsOnReadOnlyDirWithExistingConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions cannot be simulated on Windows")
	}
	dir := t.TempDir()
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Fatalf("err = %v, want a write error naming %s", err, dir)
	}
}
