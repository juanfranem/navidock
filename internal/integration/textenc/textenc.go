// Package textenc decodes the single-byte encodings older feeds and APIs
// still declare (ISO-8859-1, ISO-8859-15, Windows-1252) into UTF-8. It is the
// CharsetReader of the integrations' XML decoders; the standard library only
// reads UTF-8.
package textenc

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// windows1252 are the code points of bytes 0x80–0x9F; 0 marks the five
// bytes Windows-1252 leaves undefined, kept as their Latin-1 control code.
var windows1252 = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// latin9 are the eight bytes where ISO-8859-15 differs from ISO-8859-1.
var latin9 = map[byte]rune{
	0xA4: 0x20AC, 0xA6: 0x0160, 0xA8: 0x0161, 0xB4: 0x017D,
	0xB8: 0x017E, 0xBC: 0x0152, 0xBD: 0x0153, 0xBE: 0x0178,
}

func latin1(b byte) rune { return rune(b) }

func cp1252(b byte) rune {
	if b >= 0x80 && b <= 0x9F && windows1252[b-0x80] != 0 {
		return windows1252[b-0x80]
	}
	return rune(b)
}

func iso885915(b byte) rune {
	if r, ok := latin9[b]; ok {
		return r
	}
	return rune(b)
}

// Reader returns r decoded from the encoding label names into UTF-8. Labels
// are matched case-insensitively; UTF-8 passes through. Any other label is an
// error, so a caller never shows text decoded with the wrong table.
func Reader(label string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return r, nil
	case "iso-8859-1", "iso8859-1", "latin1", "l1":
		return &decoder{src: bufio.NewReader(r), table: latin1}, nil
	case "iso-8859-15", "iso8859-15", "latin9", "latin-9":
		return &decoder{src: bufio.NewReader(r), table: iso885915}, nil
	case "windows-1252", "cp1252":
		return &decoder{src: bufio.NewReader(r), table: cp1252}, nil
	}
	return nil, fmt.Errorf("unsupported encoding %q", label)
}

// decoder turns one byte into one rune through table.
type decoder struct {
	src   *bufio.Reader
	table func(byte) rune
	// pending holds the tail of a rune that did not fit in the last Read.
	pending []byte
}

func (d *decoder) Read(p []byte) (int, error) {
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	var buf [utf8.UTFMax]byte
	for n < len(p) {
		b, err := d.src.ReadByte()
		if err != nil {
			if n > 0 {
				return n, nil
			}
			return 0, err
		}
		size := utf8.EncodeRune(buf[:], d.table(b))
		c := copy(p[n:], buf[:size])
		n += c
		if c < size {
			d.pending = append(d.pending[:0], buf[c:size]...)
		}
	}
	return n, nil
}
