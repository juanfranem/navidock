package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Host card types need no integration: the browser renders them from their
// options alone (ADR 0058).

// Limits of the clock and note cards (M11a).
const (
	MaxTimeZoneLen = 64
	MaxCardTitle   = 60
	MaxNoteText    = 2000
	// MaxClockZones is the number of cities of a world clock (M20c).
	MaxClockZones = 6
)

// CountdownTargetLayout is the shape of a countdown target.
const CountdownTargetLayout = "2006-01-02T15:04"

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
	// Zones turns the card into world clocks: up to MaxClockZones cities,
	// instead of TimeZone (M20c).
	Zones []ClockZone `json:"zones,omitempty"`
}

// ClockZone is one city of a world clock.
type ClockZone struct {
	// TimeZone is an IANA name (required).
	TimeZone string `json:"timeZone"`
	// Label names the city; empty shows the zone's own city name.
	Label string `json:"label,omitempty"`
}

// CountdownOptions are the options of a "countdown" card (M20c).
type CountdownOptions struct {
	Title string `json:"title,omitempty"`
	// Target is a wall-clock time, "YYYY-MM-DDTHH:MM", read in TimeZone.
	Target string `json:"target"`
	// TimeZone is an IANA name; empty is the viewer's own zone.
	TimeZone string `json:"timeZone,omitempty"`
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
	v.timeZone(path+".timeZone", o.TimeZone, false)
	v.oneOf(path+".hour", o.Hour, "auto", "12", "24")
	v.text(path+".label", o.Label, false, MaxCardTitle)
	if len(o.Zones) > MaxClockZones {
		v.add(path+".zones", CodeTooMany)
	}
	if len(o.Zones) > 0 && o.TimeZone != "" {
		// The list replaces the single zone; refusing both avoids a field that
		// is silently ignored.
		v.add(path+".timeZone", CodeInvalidFormat)
	}
	for i, z := range o.Zones {
		zp := fmt.Sprintf("%s.zones[%d]", path, i)
		v.timeZone(zp+".timeZone", z.TimeZone, true)
		v.text(zp+".label", z.Label, false, MaxCardTitle)
	}
	return v.problems
}

// timeZone checks the shape of an IANA name; an empty one is valid unless
// required.
func (v *validator) timeZone(path, zone string, required bool) {
	switch {
	case zone == "" && required:
		v.add(path, CodeRequired)
	case len(zone) > MaxTimeZoneLen:
		v.add(path, CodeTooLong)
	case zone != "" && !timeZonePattern.MatchString(zone):
		v.add(path, CodeInvalidFormat)
	}
}

func validateCountdown(raw json.RawMessage, path string) []Problem {
	var o CountdownOptions
	if p := decodeOptions(raw, path, &o); p != nil {
		return p
	}
	v := validator{}
	v.text(path+".title", o.Title, false, MaxCardTitle)
	v.timeZone(path+".timeZone", o.TimeZone, false)
	// time.Parse checks the calendar (month lengths, leap years, 24:00).
	if o.Target == "" {
		v.add(path+".target", CodeRequired)
	} else if _, err := time.Parse(CountdownTargetLayout, o.Target); err != nil {
		v.add(path+".target", CodeInvalidFormat)
	}
	return v.problems
}

func canonicalCountdown(raw json.RawMessage) (json.RawMessage, error) {
	var o CountdownOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
	}
	return json.Marshal(o)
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

// Limits of the search card (M11c).
const (
	MaxSearchURL         = 500
	MaxSearchPlaceholder = 60
	// SearchPlaceholder is the slot of a custom search address that the typed
	// text fills.
	SearchPlaceholder = "%s"
)

// SearchEngines are the ids of the fixed engines of the search card; the
// addresses live in the web UI (web/src/lib/config/searchEngines.ts), and
// a shared test table keeps both lists equal. "custom" is not one of them.
var SearchEngines = []string{
	"duckduckgo", "google", "bing", "brave", "startpage", "kagi", "qwant", "ecosia",
}

// SearchCustom is the engine id that uses the card's own address.
const SearchCustom = "custom"

// SearchOptions are the options of a "search" card. The browser opens the
// engine with the typed text; the server never sees it (ADR 0061 Q1).
type SearchOptions struct {
	// Engine is one of SearchEngines or "custom"; empty is "duckduckgo".
	Engine string `json:"engine,omitempty"`
	// URL is the address of a custom engine, with one %s slot.
	URL string `json:"url,omitempty"`
	// NewTab defaults to true when absent.
	NewTab      *bool  `json:"newTab,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
}

func validateSearch(raw json.RawMessage, path string) []Problem {
	var o SearchOptions
	if p := decodeOptions(raw, path, &o); p != nil {
		return p
	}
	v := validator{}
	v.oneOf(path+".engine", o.Engine, append([]string{SearchCustom}, SearchEngines...)...)
	switch {
	case o.Engine == SearchCustom:
		v.searchURL(path+".url", o.URL)
	case o.URL != "":
		v.add(path+".url", CodeInvalidFormat)
	}
	v.text(path+".placeholder", o.Placeholder, false, MaxSearchPlaceholder)
	return v.problems
}

// searchURL checks a custom search address: an absolute http(s) address
// without user info, at most MaxSearchURL bytes, with the %s slot exactly
// once, in the path or the query, so that typed text can never reach the
// scheme or the host.
func (v *validator) searchURL(path, s string) {
	switch {
	case s == "":
		v.add(path, CodeRequired)
		return
	case len(s) > MaxSearchURL:
		v.add(path, CodeTooLong)
		return
	}
	// Only the scheme is compared without case: the slot is "%s" as written,
	// so positions are taken from the address itself.
	rest, ok := "", false
	for _, scheme := range []string{"http://", "https://"} {
		if len(s) >= len(scheme) && strings.EqualFold(s[:len(scheme)], scheme) {
			rest, ok = s[len(scheme):], true
		}
	}
	if !ok || strings.Count(s, SearchPlaceholder) != 1 {
		v.add(path, CodeInvalidURL)
		return
	}
	// The slot must come after the authority (host, port, user info) and
	// before any fragment.
	slot := strings.Index(s, SearchPlaceholder)
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	end := len(s) - len(rest) + len(authority)
	if slot < end || strings.Contains(authority, "@") ||
		(strings.Contains(s, "#") && slot > strings.Index(s, "#")) ||
		!isWebURL(strings.Replace(s, SearchPlaceholder, "x", 1)) {
		v.add(path, CodeInvalidURL)
	}
}

func canonicalSearch(raw json.RawMessage) (json.RawMessage, error) {
	var o SearchOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
	}
	if o.Engine == "duckduckgo" {
		o.Engine = ""
	}
	if o.NewTab != nil && *o.NewTab {
		o.NewTab = nil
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
