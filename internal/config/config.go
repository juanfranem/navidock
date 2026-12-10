// Package config holds the dashboard document: its schema, validation and
// on-disk storage (see docs/adr/0003, 0004 and 0005).
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// CurrentVersion is the schema version this binary writes. Older versions
// are read and migrated (see migrations); every schema change bumps it and
// adds a migration (ADR 0004).
const CurrentVersion = 18

// MaxDocumentBytes caps a document, both as sent (PUT /api/config) and as
// stored (indented): a document that grows past it once stored could not be
// sent back (ADR 0004).
const MaxDocumentBytes = 1 << 20

// migrations[v] upgrades a decoded version-v document to version v+1.
var migrations = map[int]func(*Document){
	// v2 only adds optional link options (status, insecureTls), so a v1
	// document is already a valid v2 document.
	1: func(*Document) {},
	// v3 only adds the optional top-level settings object (M1e).
	2: func(*Document) {},
	// v4 only adds the optional settings.theme (M2a, ADR 0009).
	3: func(*Document) {},
	// v5 only adds optional card variant and section layout (M2b, ADR 0010).
	4: func(*Document) {},
	// v6 only adds the optional settings.customCss (M2c, ADR 0011).
	5: func(*Document) {},
	// v7 only adds integration card types and the "stat" variant (M4a,
	// ADR 0014/0017); every v6 document is a valid v7 document.
	6: func(*Document) {},
	// v8 accepts cards of external plugins ("<id>.<name>"), installed or not
	// (M8b, ADR 0021); every v7 document is a valid v8 document.
	7: func(*Document) {},
	// v9 only adds the optional top-level connections (M4d1, ADR 0023).
	8: func(*Document) {},
	// v10 only adds the optional settings.theme.style (ADR 0057).
	9: func(*Document) {},
	// v11 only adds the host card types "clock" and "note" (M11a, ADR 0058);
	// every v10 document is a valid v11 document.
	10: func(*Document) {},
	// v12 only adds the host card type "bookmarks" (M11b, ADR 0058).
	11: func(*Document) {},
	// v13 only adds the host card type "search" (M11c, ADR 0058).
	12: func(*Document) {},
	// v14 only adds the optional connections[].allowActions (M17a, ADR 0073);
	// every v13 document is a valid v14 document.
	13: func(*Document) {},
	// v15 only adds the host card type "countdown" and clock.zones (M20c);
	// every v14 document is a valid v15 document.
	14: func(*Document) {},
	// v16 only adds the host card type "embed" (M20d, ADR 0084); every v15
	// document is a valid v16 document.
	15: func(*Document) {},
	// v17 only adds the style words glass, aurora and dots (M22b, ADR 0089);
	// every v16 document is a valid v17 document.
	16: func(*Document) {},
	// v18 only adds the optional section.icon (M22c, ADR 0089); every v17
	// document is a valid v18 document.
	17: func(*Document) {},
}

// Document is the whole dashboard configuration.
type Document struct {
	Version  int      `json:"version"`
	Settings Settings `json:"settings,omitzero"`
	// Connections are shared by the cards of one integration (ADR 0023).
	Connections []Connection `json:"connections,omitempty"`
	Boards      []Board      `json:"boards"`
}

// Connection is a named connection to a service (ADR 0023): its non-secret
// options, validated by the integration's connection spec. Cards refer to
// it by id through a "connection" field.
type Connection struct {
	ID          string `json:"id"`
	Integration string `json:"integration"`
	Name        string `json:"name"`
	// InsecureTLS skips certificate checks, only where the spec allows it.
	InsecureTLS bool `json:"insecureTls,omitempty"`
	// AllowActions is the "Allow actions" switch (ADR 0073), off by default;
	// only valid where the integration offers it.
	AllowActions bool            `json:"allowActions,omitempty"`
	Options      json.RawMessage `json:"options"`
}

// Settings apply to the whole dashboard. The zero value is the default and
// is left out of the stored file.
type Settings struct {
	// BlockRemoteIcons shows a letter instead of loading icon images from
	// other sites (ADR 0008).
	BlockRemoteIcons bool `json:"blockRemoteIcons,omitempty"`
	// Theme is the colour scheme and colour overrides (ADR 0009).
	Theme Theme `json:"theme,omitzero"`
	// CustomCSS is served as /api/custom.css (ADR 0011), at most MaxCustomCSS bytes.
	CustomCSS string `json:"customCss,omitempty"`
}

// Board is a dashboard page, reachable at /b/<slug>.
type Board struct {
	ID       string    `json:"id"`
	Slug     string    `json:"slug"`
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

// Section groups cards; Span is how many board columns it takes.
type Section struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Span  int    `json:"span"`
	// Layout is "grid" (default) or "list" (ADR 0010).
	Layout string `json:"layout,omitempty"`
	// Icon is one of sectionIcons, drawn before the title (ADR 0089).
	Icon  string `json:"icon,omitempty"`
	Cards []Card `json:"cards"`
}

// sectionIcons are the built-in glyphs a section may show, in the order of
// the picker (ADR 0089); the web glyph set draws the same ids.
var sectionIcons = []string{
	"media", "arr", "downloads", "network", "server", "monitoring", "home", "apps",
	"info", "other", "link", "star", "folder", "cloud", "shield", "camera",
	"music", "book", "game", "tools", "chart", "weather", "news", "calendar",
}

// Card is one tile; Options is validated by its Type.
type Card struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	// Variant is "compact" (default), "tile" (links) or "stat" (integration
	// cards that offer it) (ADR 0010, 0017).
	Variant string          `json:"variant,omitempty"`
	Options json.RawMessage `json:"options"`
}

// Stable error codes shared with the UI, which translates them (ADR 0005).
const (
	CodeRequired           = "required"
	CodeTooLong            = "too_long"
	CodeOutOfRange         = "out_of_range"
	CodeInvalidFormat      = "invalid_format"
	CodeInvalidURL         = "invalid_url"
	CodeDuplicate          = "duplicate"
	CodeTooMany            = "too_many"
	CodeUnknownField       = "unknown_field"
	CodeUnknownType        = "unknown_type"
	CodeUnsupportedVersion = "unsupported_version"
	CodeInvalidJSON        = "invalid_json"
	CodeTooLarge           = "too_large"
	// CodeUnknownConnection: a card's connection field names no connection
	// of the card's integration.
	CodeUnknownConnection = "unknown_connection"
)

// DecodeError means the input could not be read as a document at all.
type DecodeError struct {
	Code string
	// Field is the offending field name for CodeUnknownField. encoding/json
	// does not report where it is, only its name.
	Field string
	Err   error
}

func (e *DecodeError) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *DecodeError) Unwrap() error { return e.Err }

// Decode reads a document strictly and migrates it to CurrentVersion.
// Unknown fields and trailing data are errors, and the version is checked
// before anything else so a file from a newer NaviDock is reported as such
// instead of as unknown fields.
func Decode(r io.Reader) (Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Document{}, &DecodeError{Code: CodeInvalidJSON, Err: err}
	}
	version, err := fileVersion(data)
	if err != nil {
		return Document{}, err
	}

	var doc Document
	if err := DecodeStrict(data, &doc); err != nil {
		return Document{}, err
	}
	for v := version; v < CurrentVersion; v++ {
		migrations[v](&doc)
	}
	doc.Version = CurrentVersion
	return doc, nil
}

// fileVersion returns the schema version of a raw document if this binary
// can read it (1..CurrentVersion).
func fileVersion(data []byte) (int, error) {
	var head struct {
		Version *int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return 0, &DecodeError{Code: CodeInvalidJSON, Err: err}
	}
	if head.Version == nil || *head.Version < 1 || *head.Version > CurrentVersion {
		return 0, &DecodeError{
			Code: CodeUnsupportedVersion,
			Err:  fmt.Errorf("this NaviDock reads schema versions 1 to %d", CurrentVersion),
		}
	}
	return *head.Version, nil
}

// DecodeStrict decodes exactly one JSON value into v, refusing unknown
// fields and trailing data. Errors are *DecodeError.
func DecodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return &DecodeError{Code: CodeUnknownField, Field: strings.Trim(name, `"`), Err: err}
		}
		return &DecodeError{Code: CodeInvalidJSON, Err: err}
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &DecodeError{Code: CodeInvalidJSON, Err: errors.New("unexpected data after the document")}
	}
	return nil
}

// marshal returns the canonical bytes of a validated doc: indented,
// newline-terminated, empty lists as [] rather than null, and card options
// re-encoded from their validated values. It does not modify doc.
func marshal(doc Document, types integrationTypes) ([]byte, error) {
	boards := make([]Board, len(doc.Boards))
	for i, b := range doc.Boards {
		sections := make([]Section, len(b.Sections))
		for j, s := range b.Sections {
			cards := make([]Card, len(s.Cards))
			for k, c := range s.Cards {
				if ct, ok := cardTypes[c.Type]; ok {
					opts, err := ct.canonical(c.Options)
					if err != nil {
						return nil, err
					}
					c.Options = opts
				} else if types.external(c.Type) {
					opts, err := canonicalExternal(c.Options)
					if err != nil {
						return nil, err
					}
					c.Options = opts
				} else if spec, _, ok := types.reg.Lookup(c.Type); ok {
					opts, err := integration.CanonicalOptions(spec.Fields, c.Options)
					if err != nil {
						return nil, err
					}
					c.Options = opts
				}
				cards[k] = c
			}
			s.Cards = cards
			sections[j] = s
		}
		b.Sections = sections
		boards[i] = b
	}
	doc.Boards = boards
	conns := make([]Connection, len(doc.Connections))
	for i, c := range doc.Connections {
		opts, err := canonicalConnection(c, types)
		if err != nil {
			return nil, err
		}
		c.Options = opts
		conns[i] = c
	}
	doc.Connections = conns
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(body, '\n'), nil
}
