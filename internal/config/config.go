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
)

// CurrentVersion is the only schema version this binary reads and writes.
// Every schema change bumps it and adds a migration (ADR 0004).
const CurrentVersion = 1

// Document is the whole dashboard configuration.
type Document struct {
	Version int     `json:"version"`
	Boards  []Board `json:"boards"`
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
	Cards []Card `json:"cards"`
}

// Card is one tile; Options is validated by its Type.
type Card struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	W       int             `json:"w"`
	H       int             `json:"h"`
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
)

// DecodeError means the input could not be read as a document at all.
type DecodeError struct {
	Code string
	Err  error
}

func (e *DecodeError) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *DecodeError) Unwrap() error { return e.Err }

// Decode reads a document strictly: unknown fields and trailing data are
// errors, and the version is checked before anything else so a file from a
// newer NaviDock is reported as such instead of as unknown fields.
func Decode(r io.Reader) (Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Document{}, &DecodeError{Code: CodeInvalidJSON, Err: err}
	}

	var head struct {
		Version *int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Document{}, &DecodeError{Code: CodeInvalidJSON, Err: err}
	}
	if head.Version == nil || *head.Version != CurrentVersion {
		return Document{}, &DecodeError{
			Code: CodeUnsupportedVersion,
			Err:  fmt.Errorf("this NaviDock reads schema version %d", CurrentVersion),
		}
	}

	var doc Document
	if err := decodeStrict(data, &doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field") {
			return &DecodeError{Code: CodeUnknownField, Err: err}
		}
		return &DecodeError{Code: CodeInvalidJSON, Err: err}
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &DecodeError{Code: CodeInvalidJSON, Err: errors.New("unexpected data after the document")}
	}
	return nil
}

// marshal returns the canonical bytes of doc: indented, newline-terminated,
// with empty lists as [] rather than null.
func marshal(doc Document) ([]byte, error) {
	if doc.Boards == nil {
		doc.Boards = []Board{}
	}
	for i := range doc.Boards {
		b := &doc.Boards[i]
		if b.Sections == nil {
			b.Sections = []Section{}
		}
		for j := range b.Sections {
			if b.Sections[j].Cards == nil {
				b.Sections[j].Cards = []Card{}
			}
		}
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(body, '\n'), nil
}
