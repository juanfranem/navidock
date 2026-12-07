package textenc

import (
	"bytes"
	"io"
	"testing"
	"testing/iotest"
)

func TestReader(t *testing.T) {
	cases := []struct {
		label string
		in    []byte
		want  string
	}{
		{"UTF-8", []byte("caf\xc3\xa9 \xe2\x82\xac"), "café €"},
		{"utf8", []byte("ñ"), "ñ"},
		{"ISO-8859-1", []byte("caf\xe9 \xa4 \x80"), "café ¤ \u0080"},
		{"latin1", []byte("Espa\xf1a"), "España"},
		{"ISO-8859-15", []byte("caf\xe9 \xa4 \xbd"), "café € œ"},
		{"Windows-1252", []byte("\x93hola\x94 \x80 \x85 \x81"), "“hola” € … \u0081"},
		{"CP1252", []byte("\x9f"), "Ÿ"},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			r, err := Reader(c.label, bytes.NewReader(c.in))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(r)
			if err != nil || string(got) != c.want {
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// A rune split across two Reads comes out whole.
func TestReaderSmallBuffers(t *testing.T) {
	r, err := Reader("windows-1252", bytes.NewReader([]byte("a\x80b\xe9")))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(iotest.OneByteReader(r))
	if err != nil || string(got) != "a€bé" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestReaderRefusesOtherEncodings(t *testing.T) {
	for _, label := range []string{"utf-16", "shift_jis", "koi8-r", ""} {
		if _, err := Reader(label, bytes.NewReader(nil)); err == nil {
			t.Errorf("%q: no error", label)
		}
	}
}
