package background

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCheck(t *testing.T) {
	tests := []struct {
		file     string
		wantType string
		wantCode string
	}{
		{"tiny.png", "image/png", ""},
		{"tiny.jpg", "image/jpeg", ""},
		{"vp8.webp", "image/webp", ""},
		{"vp8l.webp", "image/webp", ""},
		{"vp8x.webp", "image/webp", ""},
		{"tiny.gif", "", CodeUnsupported},
		{"tiny.svg", "", CodeUnsupported},
		{"html.png", "", CodeUnsupported},
		{"truncated.png", "", CodeUnsupported},
		{"wide.png", "", CodeImageTooLarge},
		{"huge.png", "", CodeImageTooLarge},
		{"wide.webp", "", CodeImageTooLarge},
		{"huge.webp", "", CodeImageTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			data := fixture(t, tt.file)
			info, err := Check(data)
			if tt.wantCode != "" {
				var ce *Error
				if !errors.As(err, &ce) || ce.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %q", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if info.ContentType != tt.wantType {
				t.Errorf("type = %q, want %q", info.ContentType, tt.wantType)
			}
			if len(info.Version) != 16 {
				t.Errorf("version = %q, want 16 hex", info.Version)
			}
			again, _ := Check(data)
			if again.Version != info.Version {
				t.Error("version is not stable")
			}
		})
	}
}

func TestCheckVersionDiffers(t *testing.T) {
	a, _ := Check(fixture(t, "tiny.png"))
	b, _ := Check(fixture(t, "tiny.jpg"))
	if a.Version == b.Version {
		t.Fatal("different bytes gave the same version")
	}
}

func TestCheckTooBig(t *testing.T) {
	data := append(fixture(t, "tiny.png"), make([]byte, MaxBytes)...)
	var ce *Error
	if _, err := Check(data); !errors.As(err, &ce) || ce.Code != CodeTooLarge {
		t.Fatalf("err = %v, want too_large", err)
	}
}

func TestWebPSize(t *testing.T) {
	tests := []struct {
		file string
		w, h int
		ok   bool
	}{
		{"vp8.webp", 16, 8, true},
		{"vp8l.webp", 16, 8, true},
		{"vp8x.webp", 16, 8, true},
		{"wide.webp", 9000, 10, true},
		{"tiny.png", 0, 0, false},
	}
	for _, tt := range tests {
		w, h, ok := webpSize(fixture(t, tt.file))
		if w != tt.w || h != tt.h || ok != tt.ok {
			t.Errorf("%s: got %d×%d %v, want %d×%d %v", tt.file, w, h, ok, tt.w, tt.h, tt.ok)
		}
	}
}

func FuzzWebPSize(f *testing.F) {
	for _, n := range []string{"vp8.webp", "vp8l.webp", "vp8x.webp", "tiny.png"} {
		b, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
		for i := range b {
			f.Add(b[:i])
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		w, h, ok := webpSize(data)
		if ok && (w < 1 || h < 1 || w > 1<<24 || h > 1<<24) {
			t.Fatalf("size %d×%d out of range", w, h)
		}
	})
}
