package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Fetch error codes, translated by the UI (ADR 0017).
const (
	CodeNotConfigured        = "not_configured"
	CodeUpstreamUnreachable  = "upstream_unreachable"
	CodeUpstreamTimeout      = "upstream_timeout"
	CodeUpstreamStatus       = "upstream_status"
	CodeUpstreamUnauthorized = "upstream_unauthorized"
	CodeUpstreamRateLimited  = "upstream_rate_limited"
	CodeInvalidResponse      = "invalid_response"
	// CodeMissingPermission: the key is good but lacks a permission the card
	// needs; Error.Permission may name it (ADR 0066).
	CodeMissingPermission = "missing_permission"
	CodeBlockedAddress    = "blocked_address"
	CodeInvalidValue      = "invalid_value"
	// CodeMissingSecret: the card's connection needs a secret and none is
	// saved, or it was saved for another integration or address (ADR 0023).
	CodeMissingSecret = "missing_secret"
	// CodeSignInRequired: a card of a private integration asked for by a
	// guest; it is not fetched (ADR 0033 Q7 = B).
	CodeSignInRequired = "sign_in_required"
	// Cards of external plugins, never fetched (ADR 0021): the plugin is
	// not installed, failed to load, or refuses the stored options.
	CodeNotInstalled   = "not_installed"
	CodePluginError    = "plugin_error"
	CodeInvalidOptions = "invalid_options"
)

// Conditions is the weather vocabulary the UI translates and draws
// (ADR 0017); integrations map their upstream codes onto it.
var Conditions = []string{
	"clear", "partly-cloudy", "cloudy", "overcast", "fog", "drizzle", "rain",
	"showers", "thunderstorm", "snow", "sleet", "hail", "windy", "unknown",
}

// States is the vocabulary of `progress` items (ADR 0024), translated and
// drawn by the UI; integrations map their upstream states onto it.
var States = []string{"active", "paused", "queued", "warning", "error", "done"}

// View limits (ADR 0017, ADR 0024).
const (
	maxProgressItems = 50
	maxListItems     = 50
	maxForecastDays  = 7
	minTemperature   = -130
	maxTemperature   = 140 // wide enough for °F (Open-Meteo imperial)
)

func invalidValue(format string, args ...any) error {
	return &Error{Code: CodeInvalidValue, Err: fmt.Errorf(format, args...)}
}

// CheckValue checks a fetched value against the card's view and returns a
// cleaned copy: plain text only (control characters other than newlines
// removed, trimmed, cut to its limit), http/https links only, RFC 3339 times
// in UTC. Things that are wrong but optional are dropped; a value the view
// cannot show is an *Error with code invalid_value. The stat summary is kept
// only if the card type allows it. It knows no manifest texts, so `counts`
// items with a labelKey are dropped: the fetcher uses CheckValueWith.
func CheckValue(view string, stat bool, v Value) (Value, error) {
	return CheckValueWith(view, stat, v, nil)
}

// CheckValueWith is CheckValue for a card whose manifest has the English
// texts texts: a `counts` labelKey must be one of their keys (ADR 0024), a
// `list` or `progress` titleKey too (ADR 0045, ADR 0071).
func CheckValueWith(view string, stat bool, v Value, texts map[string]string) (Value, error) {
	return checkValue(view, stat, v, texts, false)
}

// CheckCardValue is CheckValueWith for a card of the given type: its view and
// stat come from the spec, and a `list` keeps an https image URL only if the
// spec has RemoteImages (ADR 0067). The fetcher uses it.
func CheckCardValue(spec CardSpec, v Value, texts map[string]string) (Value, error) {
	return checkValue(spec.View, spec.Stat, v, texts, spec.RemoteImages)
}

func checkValue(view string, stat bool, v Value, texts map[string]string, remoteImages bool) (Value, error) {
	var out Value
	var err error
	switch view {
	case "counts":
		out.Data, err = checkCounts(v.Data, texts)
	case "gauge":
		out.Data, err = checkGauge(v.Data, texts)
	case "chart":
		out.Data, err = checkChart(v.Data, texts)
	case "list":
		out.Data, err = checkList(v.Data, texts, remoteImages)
	case "forecast":
		out.Data, err = checkForecast(v.Data)
	case "progress":
		out.Data, err = checkProgress(v.Data, texts)
	case "status":
		out.Data, err = checkStatus(v.Data)
	case "entities":
		out.Data, err = checkEntities(v.Data)
	case "image":
		out.Data, err = checkImage(v.Data)
	case "posters":
		out.Data, err = checkPosters(v.Data)
	default:
		return Value{}, invalidValue("unknown view %q", view)
	}
	if err != nil {
		return Value{}, err
	}
	if stat && v.Stat != nil {
		out.Stat = checkStat(*v.Stat, texts)
	}
	return out, nil
}

// decodeData decodes view data strictly: unknown keys are refused.
func decodeData(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return invalidValue("data: %v", err)
	}
	return nil
}

// Levels is the vocabulary of the optional `level` of `list` items
// (ADR 0024), translated and drawn by the UI; anything else is dropped.
var Levels = []string{"info", "warning", "error"}

// TimeStyles is the vocabulary of the optional `timeStyle` of `list` items:
// "dayTime" writes the weekday, day, month and hour in the viewer's zone, "day"
// the weekday, day and month of the UTC date of `time` (an all-day event is the
// same day for every viewer). Anything else is dropped.
var TimeStyles = []string{"day", "dayTime"}

type listItem struct {
	// ID is the item's id for host actions (M17d), kept only in the form of
	// StatusIDPattern; the row never shows it.
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	// TitleKey is a key of the card's manifest texts that names the item in
	// the reader's language; Title is the fallback (ADR 0045).
	TitleKey string `json:"titleKey,omitempty"`
	URL      string `json:"url,omitempty"`
	Source   string `json:"source,omitempty"`
	Time     string `json:"time,omitempty"`
	// TimeStyle says how the UI writes Time: one of TimeStyles, else the
	// relative time.
	TimeStyle string `json:"timeStyle,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Level     string `json:"level,omitempty"`
	// Image is a YouTube thumbnail (M7e, Q1 = B; see ThumbnailPattern), a
	// card image reference (ADR 0047; see CardImagePattern) or, for card types
	// with CardSpec.RemoteImages only, an https image (ADR 0067; see
	// IsRemoteImageURL).
	Image string `json:"image,omitempty"`
	// Shape is the proportions of a card image reference's cover (ADR 0064);
	// absent or "wide" is the 96x54 thumbnail.
	Shape string `json:"shape,omitempty"`
}

// ListShapes is the vocabulary of the `shape` of `list` items (ADR 0064):
// Shapes plus "wide", the 16:9 thumbnail. Anything else is dropped.
var ListShapes = []string{"poster", "square", "wide"}

// ThumbnailPattern is one of the two images a `list` item may carry (M7e): a
// YouTube thumbnail of a well-formed video id, the exact form the maintainer
// approved (Q1 = B). Any other value is dropped, so no integration or plugin
// can make viewers' browsers load images from another host. The UI reader
// (web/src/lib/integrations/views.ts) uses the same pattern.
var ThumbnailPattern = regexp.MustCompile(`^https://i\.ytimg\.com/vi/[A-Za-z0-9_-]{11}/mqdefault\.jpg$`)

// CardImagePattern is the other: a reference to an image target of the
// item's own card, served by NaviDock at /api/cards/<card id>/image?target=…
// (ADR 0047). Values are shared by identical cards, so the card id is added
// by the UI. Same pattern as the UI's CARD_IMAGE.
var CardImagePattern = regexp.MustCompile(`^card-image:[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func checkList(raw json.RawMessage, texts map[string]string, remoteImages bool) (json.RawMessage, error) {
	var in struct {
		Items *[]listItem `json:"items"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil {
		return nil, invalidValue("list: no items")
	}
	items := make([]listItem, 0, min(len(*in.Items), maxListItems))
	for _, it := range *in.Items {
		if len(items) == maxListItems {
			break
		}
		it.Title = cleanText(it.Title, 300)
		if it.Title == "" {
			continue
		}
		if !StatusIDPattern.MatchString(it.ID) {
			it.ID = ""
		}
		if _, known := texts[it.TitleKey]; !known {
			it.TitleKey = ""
		}
		it.Source = cleanText(it.Source, 100)
		it.Summary = cleanText(it.Summary, 500)
		if !IsWebURL(it.URL) || len(it.URL) > maxURLLength || hasUserinfo(it.URL) {
			it.URL = ""
		}
		it.Time = cleanTime(it.Time)
		if !slices.Contains(TimeStyles, it.TimeStyle) {
			it.TimeStyle = ""
		}
		if !slices.Contains(Levels, it.Level) {
			it.Level = ""
		}
		keep := ThumbnailPattern.MatchString(it.Image) || CardImagePattern.MatchString(it.Image) ||
			remoteImages && IsRemoteImageURL(it.Image)
		if !keep {
			it.Image = ""
		}
		// A shape sizes the card's own artwork only: a thumbnail or a remote
		// picture keeps the default frame.
		if !CardImagePattern.MatchString(it.Image) || !slices.Contains(ListShapes, it.Shape) {
			it.Shape = ""
		}
		items = append(items, it)
	}
	return json.Marshal(struct {
		Items []listItem `json:"items"`
	}{items})
}

// imageData is the `image` view (ADR 0047): one image of the card, named by
// its target; the UI loads it from the card's image route.
type imageData struct {
	Target string `json:"target"`
	Alt    string `json:"alt,omitempty"`
}

// checkImage checks the `image` view: a target that ImageTargetPattern
// accepts, else invalid_value; alt is plain text.
func checkImage(raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Target *string `json:"target"`
		Alt    string  `json:"alt"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Target == nil || !ImageTargetPattern.MatchString(*in.Target) {
		return nil, invalidValue("image: bad target")
	}
	return json.Marshal(imageData{Target: *in.Target, Alt: cleanText(in.Alt, 100)})
}

// Shapes is the vocabulary of the `shape` of `posters` and `progress` items
// (ADR 0064): the cover's proportions, 2:3 or 1:1. Anything else is dropped
// and the UI reads an absent shape as "poster".
var Shapes = []string{"poster", "square"}

// maxPosterItems is the `posters` item limit (ADR 0064).
const maxPosterItems = 24

type posterItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Time     string `json:"time,omitempty"`
	URL      string `json:"url,omitempty"`
	Image    string `json:"image,omitempty"`
	Shape    string `json:"shape,omitempty"`
}

// checkPosters checks the `posters` view (ADR 0064): items without a title are
// skipped, wrong optional fields dropped. Its image is only a card image
// reference, never a remote address.
func checkPosters(raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Items *[]posterItem `json:"items"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil {
		return nil, invalidValue("posters: no items")
	}
	items := make([]posterItem, 0, min(len(*in.Items), maxPosterItems))
	for _, it := range *in.Items {
		if len(items) == maxPosterItems {
			break
		}
		it.Title = cleanText(it.Title, 300)
		if it.Title == "" {
			continue
		}
		it.Subtitle = cleanText(it.Subtitle, 300)
		it.Time = cleanTime(it.Time)
		if !IsWebURL(it.URL) || len(it.URL) > maxURLLength || hasUserinfo(it.URL) {
			it.URL = ""
		}
		if !CardImagePattern.MatchString(it.Image) {
			it.Image = ""
		}
		if !slices.Contains(Shapes, it.Shape) {
			it.Shape = ""
		}
		items = append(items, it)
	}
	return json.Marshal(struct {
		Items []posterItem `json:"items"`
	}{items})
}

type progressItem struct {
	// ID is the item's id for host actions (M17b), kept only in the form of
	// StatusIDPattern; the row never shows it.
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	// TitleKey is a key of the card's manifest texts that names the item in
	// the reader's language; Title is the fallback (ADR 0045, ADR 0071).
	TitleKey string `json:"titleKey,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
	// Image is a card image reference, the cover of the row (ADR 0064).
	Image string `json:"image,omitempty"`
	Shape string `json:"shape,omitempty"`
}

// checkProgress checks the `progress` view (ADR 0024): wrong optional
// fields are dropped (an unknown titleKey too), items without a title skipped.
func checkProgress(raw json.RawMessage, texts map[string]string) (json.RawMessage, error) {
	var in struct {
		Items *[]struct {
			progressItem
			Progress json.RawMessage `json:"progress"`
		} `json:"items"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil {
		return nil, invalidValue("progress: no items")
	}
	items := make([]progressItem, 0, min(len(*in.Items), maxProgressItems))
	for _, raw := range *in.Items {
		if len(items) == maxProgressItems {
			break
		}
		it := raw.progressItem
		if !StatusIDPattern.MatchString(it.ID) {
			it.ID = ""
		}
		it.Title = cleanText(it.Title, 300)
		if it.Title == "" {
			continue
		}
		if _, known := texts[it.TitleKey]; !known {
			it.TitleKey = ""
		}
		it.Subtitle = cleanText(it.Subtitle, 300)
		it.Summary = cleanText(it.Summary, 500)
		if !IsWebURL(it.URL) || len(it.URL) > maxURLLength || hasUserinfo(it.URL) {
			it.URL = ""
		}
		it.Progress = nil
		if p, ok := boundedInt(raw.Progress, 0, 100); ok {
			it.Progress = &p
		}
		if !slices.Contains(States, it.State) {
			it.State = ""
		}
		it.ETA = cleanTime(it.ETA)
		if !CardImagePattern.MatchString(it.Image) {
			it.Image = ""
		}
		if !slices.Contains(Shapes, it.Shape) {
			it.Shape = ""
		}
		items = append(items, it)
	}
	return json.Marshal(struct {
		Items []progressItem `json:"items"`
	}{items})
}

type forecastDay struct {
	Date       string `json:"date"`
	Condition  string `json:"condition"`
	Min        int64  `json:"min"`
	Max        int64  `json:"max"`
	PrecipProb *int64 `json:"precipProb,omitempty"`
}

func checkForecast(raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Place    string `json:"place"`
		IssuedAt string `json:"issuedAt"`
		Days     []struct {
			Date       string          `json:"date"`
			Condition  string          `json:"condition"`
			Min        json.RawMessage `json:"min"`
			Max        json.RawMessage `json:"max"`
			PrecipProb json.RawMessage `json:"precipProb"`
		} `json:"days"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if len(in.Days) == 0 {
		return nil, invalidValue("forecast: no days")
	}
	days := make([]forecastDay, 0, maxForecastDays)
	for i, d := range in.Days {
		if i == maxForecastDays {
			break
		}
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
			return nil, invalidValue("forecast day %d: date %q", i, d.Date)
		}
		if !slices.Contains(Conditions, d.Condition) {
			return nil, invalidValue("forecast day %d: condition %q", i, d.Condition)
		}
		lo, okLo := boundedInt(d.Min, minTemperature, maxTemperature)
		hi, okHi := boundedInt(d.Max, minTemperature, maxTemperature)
		if !okLo || !okHi {
			return nil, invalidValue("forecast day %d: temperatures", i)
		}
		day := forecastDay{Date: d.Date, Condition: d.Condition, Min: lo, Max: hi}
		if len(d.PrecipProb) > 0 && string(d.PrecipProb) != "null" {
			p, ok := boundedInt(d.PrecipProb, 0, 100)
			if !ok {
				return nil, invalidValue("forecast day %d: precipProb", i)
			}
			day.PrecipProb = &p
		}
		days = append(days, day)
	}
	return json.Marshal(struct {
		Place    string        `json:"place"`
		IssuedAt string        `json:"issuedAt,omitempty"`
		Days     []forecastDay `json:"days"`
	}{cleanText(in.Place, 100), cleanTime(in.IssuedAt), days})
}

// StatusStates is the `status` view vocabulary the UI translates and colours
// (ADR 0042); anything else becomes "unknown".
var StatusStates = []string{"ok", "running", "paused", "stopped", "warning", "error", "unknown"}

// Usage is a `status` row's space used, in bytes.
type Usage struct {
	Used  int64 `json:"used"`
	Total int64 `json:"total"`
}

// StatusRow is one row of the `status` view (ADR 0042).
type StatusRow struct {
	// ID is an opaque target for card actions (ADR 0043), items only.
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	State string `json:"state"`
	Usage *Usage `json:"usage,omitempty"`
	Temp  *int64 `json:"temp,omitempty"`
	URL   string `json:"url,omitempty"`
}

// StatusData is the data of the `status` view.
type StatusData struct {
	Summary *StatusRow  `json:"summary,omitempty"`
	Items   []StatusRow `json:"items"`
}

// StatusIDPattern is the form of a `status` item id (M7d): 1–255 bytes of
// letters, digits and . _ : -, starting with a letter or digit. Mirrored in
// web/src/lib/integrations/status.ts.
var StatusIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,254}$`)

// Limits of the `status` view (ADR 0042).
const (
	maxStatusName = 100
	minStatusTemp = -40
	maxStatusTemp = 150
	maxUsageBytes = 1 << 53
)

type rawStatusRow struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	State string          `json:"state"`
	Usage json.RawMessage `json:"usage"`
	Temp  json.RawMessage `json:"temp"`
	URL   string          `json:"url"`
}

func checkStatus(raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Summary *rawStatusRow   `json:"summary"`
		Items   *[]rawStatusRow `json:"items"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil {
		return nil, invalidValue("status: no items")
	}
	var out StatusData
	if in.Summary != nil {
		if r, ok := checkStatusRow(*in.Summary); ok {
			r.ID = "" // a summary is never an action target
			out.Summary = &r
		}
	}
	out.Items = make([]StatusRow, 0, min(len(*in.Items), maxListItems))
	seen := map[string]bool{}
	for _, it := range *in.Items {
		if len(out.Items) == maxListItems {
			break
		}
		if r, ok := checkStatusRow(it); ok {
			if seen[r.ID] {
				r.ID = ""
			} else if r.ID != "" {
				seen[r.ID] = true
			}
			out.Items = append(out.Items, r)
		}
	}
	return json.Marshal(out)
}

// checkStatusRow cleans one row; a row without a name is dropped.
func checkStatusRow(in rawStatusRow) (StatusRow, bool) {
	r := StatusRow{Name: cleanText(in.Name, maxStatusName), State: in.State}
	if r.Name == "" {
		return StatusRow{}, false
	}
	if StatusIDPattern.MatchString(in.ID) {
		r.ID = in.ID
	}
	if !slices.Contains(StatusStates, r.State) {
		r.State = "unknown"
	}
	r.Usage = checkUsage(in.Usage)
	if t, ok := boundedInt(in.Temp, minStatusTemp, maxStatusTemp); ok {
		r.Temp = &t
	}
	if IsWebURL(in.URL) && len(in.URL) <= maxURLLength && !hasUserinfo(in.URL) {
		r.URL = in.URL
	}
	return r, true
}

// checkUsage returns a usage with whole byte counts, 0 ≤ used ≤ total,
// 0 < total ≤ 2^53, or nil.
func checkUsage(raw json.RawMessage) *Usage {
	var u struct {
		Used  json.RawMessage `json:"used"`
		Total json.RawMessage `json:"total"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &u) != nil {
		return nil
	}
	total, okT := boundedInt(u.Total, 1, maxUsageBytes)
	used, okU := boundedInt(u.Used, 0, total)
	if !okT || !okU {
		return nil
	}
	return &Usage{Used: used, Total: total}
}

// CountItem is one named number of the `counts` view (ADR 0024): exactly
// one of Label (data text, e.g. a library name) or LabelKey (a key of the
// card's own manifest texts).
type CountItem struct {
	Label    string `json:"label,omitempty"`
	LabelKey string `json:"labelKey,omitempty"`
	Value    int64  `json:"value"`
	URL      string `json:"url,omitempty"`
}

// CountsData is the data of the `counts` view.
type CountsData struct {
	Items []CountItem `json:"items"`
}

// Limits of the `counts` view (ADR 0024).
const (
	maxCountItems = 20
	maxCountLabel = 100
	maxCountValue = 1<<53 - 1
)

// checkCounts checks the `counts` view: a bad value or both label kinds make
// the value invalid; an item without a label, or whose labelKey is not in
// texts, is skipped.
func checkCounts(raw json.RawMessage, texts map[string]string) (json.RawMessage, error) {
	var in struct {
		Items *[]struct {
			CountItem
			Value json.RawMessage `json:"value"`
		} `json:"items"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil {
		return nil, invalidValue("counts: no items")
	}
	out := CountsData{Items: make([]CountItem, 0, min(len(*in.Items), maxCountItems))}
	for i, raw := range *in.Items {
		if len(out.Items) == maxCountItems {
			break
		}
		it := raw.CountItem
		n, ok := boundedInt(raw.Value, 0, maxCountValue)
		if !ok {
			return nil, invalidValue("counts item %d: value %s", i, raw.Value)
		}
		if it.Label != "" && it.LabelKey != "" {
			return nil, invalidValue("counts item %d: both label and labelKey", i)
		}
		it.Value = n
		it.Label = cleanText(it.Label, maxCountLabel)
		if _, known := texts[it.LabelKey]; it.LabelKey != "" && !known {
			continue
		}
		if it.Label == "" && it.LabelKey == "" {
			continue
		}
		if !IsWebURL(it.URL) || len(it.URL) > maxURLLength || hasUserinfo(it.URL) {
			it.URL = ""
		}
		out.Items = append(out.Items, it)
	}
	return json.Marshal(out)
}

// boundedInt reads a whole JSON number within [lo, hi].
func boundedInt(raw json.RawMessage, lo, hi int64) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	n, ok := integer(raw)
	return n, ok && n >= lo && n <= hi
}

func checkStat(s Stat, texts map[string]string) *Stat {
	s.Value = cleanText(s.Value, 16)
	if s.Value == "" {
		return nil
	}
	s.Unit = cleanText(s.Unit, 8)
	s.Label = cleanText(s.Label, 100)
	var keys []string
	for _, k := range strings.Fields(s.LabelKeys) {
		if _, ok := texts[k]; ok && len(keys) < maxStatLabelKeys && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	s.LabelKeys = strings.Join(keys, " ")
	if len(keys) > 0 {
		s.Label = ""
	}
	if !slices.Contains(Conditions, s.Condition) {
		s.Condition = ""
	}
	return &s
}

// maxStatLabelKeys is how many words a stat label may be made of.
const maxStatLabelKeys = 8

// cleanText removes control characters other than newlines and the
// direction overrides that can disguise text, trims, and cuts to maxRunes.
func cleanText(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > maxRunes {
		s = strings.TrimSpace(string(r[:maxRunes]))
	}
	return s
}

// hasUserinfo reports a link like https://bank.example@evil.example, which
// reads as one site and opens another.
func hasUserinfo(s string) bool {
	u, err := url.Parse(s)
	return err != nil || u.User != nil
}

// cleanTime returns s as RFC 3339 in UTC, or "" if it is not RFC 3339.
func cleanTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// StatusError maps an upstream HTTP status to its fetch error: nil for 2xx,
// upstream_unauthorized for 401/403, upstream_rate_limited for 429 and
// upstream_status for the rest (ADR 0017).
func StatusError(status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &Error{Code: CodeUpstreamUnauthorized, Status: status}
	case status == http.StatusTooManyRequests:
		return &Error{Code: CodeUpstreamRateLimited, Status: status}
	}
	return &Error{Code: CodeUpstreamStatus, Status: status}
}

// ReadBody reads at most limit bytes of a response body and always closes it.
// A larger body is an *Error with code invalid_response, so an upstream
// cannot make NaviDock hold more than the integration expects.
func ReadBody(resp *http.Response, limit int64) ([]byte, error) {
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, &Error{Code: CodeInvalidResponse, Err: errors.New("response body too large")}
	}
	return body, nil
}
