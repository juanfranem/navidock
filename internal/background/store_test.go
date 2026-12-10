package background

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Current(); ok {
		t.Fatal("empty store reports a picture")
	}
	if err := s.Delete(); err != nil {
		t.Fatalf("Delete on empty store: %v", err)
	}

	png := fixture(t, "tiny.png")
	info, err := s.Put(png)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "background"))
	if err != nil || string(got) != string(png) {
		t.Fatalf("file not written (%v)", err)
	}
	if s.Path() != filepath.Join(dir, "background") {
		t.Errorf("Path = %q", s.Path())
	}
	if cur, ok := s.Current(); !ok || cur != info {
		t.Fatalf("Current = %v %v, want %v", cur, ok, info)
	}

	jpg := fixture(t, "tiny.jpg")
	info2, err := s.Put(jpg)
	if err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(s.Path())
	if string(got) != string(jpg) || info2 == info || info2.ContentType != "image/jpeg" {
		t.Fatalf("replace failed: %v", info2)
	}

	// A refused picture leaves the stored one alone.
	if _, err := s.Put(fixture(t, "tiny.gif")); err == nil {
		t.Fatal("gif accepted")
	}
	if got, _ = os.ReadFile(s.Path()); string(got) != string(jpg) {
		t.Fatal("refused put changed the file")
	}

	// A new Open restores it.
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cur, ok := s2.Current(); !ok || cur != info2 {
		t.Fatalf("restored = %v %v, want %v", cur, ok, info2)
	}

	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Path()); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}
	if _, ok := s.Current(); ok {
		t.Fatal("Current after Delete")
	}
}

func TestOpenInvalidFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "background"), fixture(t, "tiny.gif"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, ok := s.Current(); ok {
		t.Fatal("invalid file reported as a picture")
	}
	if _, err := os.Stat(s.Path()); err != nil {
		t.Fatal("invalid file was deleted")
	}
}

// Read returns the bytes with the info that matches them and leaves no file
// open: on Windows an open file would make the next Put or Delete fail.
func TestStoreRead(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := s.Read(); ok || err != nil {
		t.Fatalf("empty store Read: ok=%v err=%v", ok, err)
	}
	png := fixture(t, "tiny.png")
	want, err := s.Put(png)
	if err != nil {
		t.Fatal(err)
	}
	info, data, ok, err := s.Read()
	if err != nil || !ok || info != want || string(data) != string(png) {
		t.Fatalf("Read = %+v, %d bytes, %v, %v; want %+v", info, len(data), ok, err, want)
	}
	if _, err := s.Put(fixture(t, "tiny.jpg")); err != nil {
		t.Fatalf("Put after Read: %v", err)
	}
	if _, _, _, err := s.Read(); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); err != nil {
		t.Fatalf("Delete after Read: %v", err)
	}
}
