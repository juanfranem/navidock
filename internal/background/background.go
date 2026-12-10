// Package background keeps the dashboard's uploaded background picture: one
// file in the data directory, checked from its bytes (ADR 0091).
package background

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	_ "image/jpeg" // registers the JPEG decoder for image.DecodeConfig
	_ "image/png"  // registers the PNG decoder for image.DecodeConfig
	"net/http"
)

// Limits of an uploaded picture.
const (
	MaxBytes  = 5 << 20
	MaxSide   = 8192
	MaxPixels = 7680 * 4320
)

// Error codes of Check, as sent in the API error body.
const (
	CodeTooLarge      = "too_large"
	CodeUnsupported   = "unsupported_image"
	CodeImageTooLarge = "image_too_large"
)

// Error is a refused picture; Code is one of the Code constants.
type Error struct{ Code string }

func (e *Error) Error() string { return "background picture refused: " + e.Code }

// Info describes the stored picture: its sniffed type and a version (the first
// 16 hex characters of the SHA-256 of its bytes).
type Info struct {
	ContentType string
	Version     string
}

// Check validates picture bytes without decoding pixels: size, type sniffed
// from the bytes, then the dimensions read from the header.
func Check(data []byte) (Info, error) {
	if len(data) > MaxBytes {
		return Info{}, &Error{CodeTooLarge}
	}
	ct := http.DetectContentType(data)
	var w, h int
	switch ct {
	case "image/png", "image/jpeg":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return Info{}, &Error{CodeUnsupported}
		}
		w, h = cfg.Width, cfg.Height
	case "image/webp":
		var ok bool
		if w, h, ok = webpSize(data); !ok {
			return Info{}, &Error{CodeUnsupported}
		}
	default:
		return Info{}, &Error{CodeUnsupported}
	}
	if w < 1 || h < 1 {
		return Info{}, &Error{CodeUnsupported}
	}
	if w > MaxSide || h > MaxSide || w*h > MaxPixels {
		return Info{}, &Error{CodeImageTooLarge}
	}
	sum := sha256.Sum256(data)
	return Info{ContentType: ct, Version: hex.EncodeToString(sum[:8])}, nil
}

// webpSize reads the canvas size from the RIFF header of a WebP file (VP8,
// VP8L or VP8X chunk). It looks at the first 30 bytes only and never panics.
func webpSize(b []byte) (w, h int, ok bool) {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, false
	}
	switch string(b[12:16]) {
	case "VP8 ":
		if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, false
		}
		w = int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h = int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
	case "VP8L":
		if b[20] != 0x2f {
			return 0, 0, false
		}
		v := binary.LittleEndian.Uint32(b[21:25])
		w = int(v&0x3fff) + 1
		h = int(v>>14&0x3fff) + 1
	case "VP8X":
		w = int(b[24]) | int(b[25])<<8 | int(b[26])<<16
		h = int(b[27]) | int(b[28])<<8 | int(b[29])<<16
		w++
		h++
	default:
		return 0, 0, false
	}
	if w < 1 || h < 1 {
		return 0, 0, false
	}
	return w, h, true
}
