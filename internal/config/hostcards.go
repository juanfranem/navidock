package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// Host card types need no integration: the browser renders them from their
// options alone (ADR 0058).

// Limits of the clock and note cards (M11a).
const (
	MaxTimeZoneLen = 64
	MaxCardTitle   = 60
	MaxNoteText    = 2000
)

// timeZonePattern is the shape of an IANA time zone name. The server carries
// no time zone database, so only the browser knows which names exist.
var timeZonePattern = regexp.MustCompile(`^[A-Za-z0-9_+/-]+$`)

// ClockOptions are the options of a "clock" card.
type ClockOptions struct {
	// TimeZone is an IANA name; empty is the viewer's own zone.
	TimeZone string `json:"timeZone,omitempty"`
	// Hour is "auto" (the language's habit, the default), "12" or "24".
	Hour string `json:"hour,omitempty"`
	// ShowDate defaults to true when absent.
	ShowDate    *bool  `json:"showDate,omitempty"`
	ShowSeconds bool   `json:"showSeconds,omitempty"`
	Label       string `json:"label,omitempty"`
}

// NoteOptions are the options of a "note" card.
type NoteOptions struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

// decodeOptions strictly decodes a card's options; problems is non-nil when
// they are not an object of the right shape.
func decodeOptions(raw json.RawMessage, path string, into any) []Problem {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := DecodeStrict(raw, into); err != nil {
		var de *DecodeError
		if errors.As(err, &de) && de.Code == CodeUnknownField {
			return []Problem{{path, CodeUnknownField}}
		}
		return []Problem{{path, CodeInvalidFormat}}
	}
	return nil
}

func validateClock(raw json.RawMessage, path string) []Problem {
	var o ClockOptions
	if p := decodeOptions(raw, path, &o); p != nil {
		return p
	}
	v := validator{}
	switch {
	case len(o.TimeZone) > MaxTimeZoneLen:
		v.add(path+".timeZone", CodeTooLong)
	case o.TimeZone != "" && !timeZonePattern.MatchString(o.TimeZone):
		v.add(path+".timeZone", CodeInvalidFormat)
	}
	v.oneOf(path+".hour", o.Hour, "auto", "12", "24")
	v.text(path+".label", o.Label, false, MaxCardTitle)
	return v.problems
}

func canonicalClock(raw json.RawMessage) (json.RawMessage, error) {
	var o ClockOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
	}
	if o.Hour == "auto" {
		o.Hour = ""
	}
	if o.ShowDate != nil && *o.ShowDate {
		o.ShowDate = nil
	}
	return json.Marshal(o)
}

func validateNote(raw json.RawMessage, path string) []Problem {
	var o NoteOptions
	if p := decodeOptions(raw, path, &o); p != nil {
		return p
	}
	v := validator{}
	v.text(path+".title", o.Title, false, MaxCardTitle)
	v.text(path+".text", o.Text, true, MaxNoteText)
	return v.problems
}

func canonicalNote(raw json.RawMessage) (json.RawMessage, error) {
	var o NoteOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
	}
	return json.Marshal(o)
}

// Limits of the bookmarks card (M11b).
const (
	MaxBookmarks     = 20
	MaxBookmarkLabel = 60
)

// Bookmark is one link of a "bookmarks" card; its URL and icon follow the
// rules of the link card.
type Bookmark struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	Icon  string `json:"icon,omitempty"`
}

// BookmarksOptions are the options of a "bookmarks" card.
type BookmarksOptions struct {
	Title string     `json:"title,omitempty"`
	Links []Bookmark `json:"links"`
}

func validateBookmarks(raw json.RawMessage, path string) []Problem {
	var o BookmarksOptions
	if p := decodeOptions(raw, path, &o); p != nil {
		return p
	}
	v := validator{}
	v.text(path+".title", o.Title, false, MaxCardTitle)
	switch {
	case len(o.Links) == 0:
		v.add(path+".links", CodeRequired)
	case len(o.Links) > MaxBookmarks:
		v.add(path+".links", CodeTooMany)
	}
	for i, l := range o.Links {
		lp := fmt.Sprintf("%s.links[%d]", path, i)
		v.text(lp+".label", l.Label, true, MaxBookmarkLabel)
		v.linkURL(lp+".url", l.URL)
		v.linkIcon(lp+".icon", l.Icon)
	}
	return v.problems
}

func canonicalBookmarks(raw json.RawMessage) (json.RawMessage, error) {
	var o BookmarksOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
	}
	return json.Marshal(o)
}

// HostCardType describes one host card type for documentation checks.
type HostCardType struct {
	// Type is the card type, e.g. "link".
	Type string
	// OptionKeys are the keys of its options, in schema order.
	OptionKeys []string
}

// HostCardTypes lists every host card type (ADR 0058), sorted by type, so
// that a future one cannot be left out of the card gallery.
func HostCardTypes() []HostCardType {
	var out []HostCardType
	for typ, ct := range cardTypes {
		out = append(out, HostCardType{Type: typ, OptionKeys: jsonKeys(ct.options)})
	}
	slices.SortFunc(out, func(a, b HostCardType) int { return strings.Compare(a.Type, b.Type) })
	return out
}

// jsonKeys returns the JSON names of a struct's fields, in order.
func jsonKeys(v any) []string {
	rt := reflect.TypeOf(v)
	var keys []string
	for i := range rt.NumField() {
		if name, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			keys = append(keys, name)
		}
	}
	return keys
}
