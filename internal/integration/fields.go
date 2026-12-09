package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Field types (ADR 0015).
const (
	FieldText    = "text"
	FieldURL     = "url"
	FieldNumber  = "number"
	FieldBoolean = "boolean"
	FieldSelect  = "select"
	FieldList    = "list"
	// FieldConnection's value is the id of a connection of the same
	// integration (ADR 0023), or of Field.Integration when set (ADR 0060).
	FieldConnection = "connection"
)

// ImportYouTubeTakeout is the only Field.Import value: the card form offers
// to fill the list with the channel ids of a Google Takeout
// subscriptions.csv, read in the browser (M7f).
const ImportYouTubeTakeout = "youtube-takeout"

// SearchAEMETMunicipality is the only Field.Search value: the card form
// offers to find the municipality by name in the embedded INE list and
// stores its 5-digit code in the text field (M13c).
const SearchAEMETMunicipality = "aemet-municipality"

// connectionIDPattern is the config id pattern a connection field's value
// must match; whether the id exists is a document rule (config).
var connectionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// Problem codes, the same strings as config's (ADR 0005).
const (
	codeRequired      = "required"
	codeTooLong       = "too_long"
	codeOutOfRange    = "out_of_range"
	codeInvalidFormat = "invalid_format"
	codeInvalidURL    = "invalid_url"
	codeDuplicate     = "duplicate"
	codeTooMany       = "too_many"
	codeUnknownField  = "unknown_field"
	// codeNonASCIIHost: a url's host must be typed in punycode (xn--...).
	codeNonASCIIHost = "non_ascii_host"
)

const (
	defaultMaxLength = 200
	maxURLLength     = 2048
)

// Field is one card option (ADR 0015).
type Field struct {
	Key       string   `json:"key"`
	Type      string   `json:"type"`
	LabelKey  string   `json:"labelKey"`
	HelpKey   string   `json:"helpKey,omitempty"`
	Required  bool     `json:"required,omitempty"`
	MaxLength int      `json:"maxLength,omitempty"` // text and list of text; 0 = 200
	Min       *int     `json:"min,omitempty"`       // number
	Max       *int     `json:"max,omitempty"`       // number
	Choices   []Choice `json:"choices,omitempty"`   // select
	Items     string   `json:"items,omitempty"`     // list: "text" or "url"
	MaxItems  int      `json:"maxItems,omitempty"`  // list
	Import    string   `json:"import,omitempty"`    // list of text: ImportYouTubeTakeout
	Search    string   `json:"search,omitempty"`    // text: SearchAEMETMunicipality
	// Integration, on a connection field of a built-in card, names the
	// integration whose connections the field accepts, which may be another
	// than the card's own (ADR 0060). Such a field may be optional.
	Integration string          `json:"integration,omitempty"`
	Default     json.RawMessage `json:"default,omitempty"`
}

// Choice is one value of a select field.
type Choice struct {
	Value    string `json:"value"`
	LabelKey string `json:"labelKey"`
}

func (f Field) maxLength() int {
	if f.MaxLength == 0 {
		return defaultMaxLength
	}
	return f.MaxLength
}

// ValidateOptions checks a card's options against its fields. path is the
// JSON path of the options object; problems carry full paths, in field order.
func ValidateOptions(fields []Field, raw json.RawMessage, path string) []Problem {
	values, ok := decodeObject(raw)
	if !ok {
		return []Problem{{path, codeInvalidFormat}}
	}
	known := make(map[string]bool, len(fields))
	for _, f := range fields {
		known[f.Key] = true
	}
	for k := range values {
		if !known[k] {
			return []Problem{{path, codeUnknownField}}
		}
	}
	var problems []Problem
	for _, f := range fields {
		_, ps := checkField(f, values[f.Key], path+"."+f.Key)
		problems = append(problems, ps...)
	}
	return problems
}

// CheckCardOptions runs every check of a card's options: the field schema,
// then the integration's own rules (OptionsValidator) if the fields pass.
// Config runs it on save for built-in cards, the values handler before
// fetching a card of an external plugin.
func CheckCardOptions(spec CardSpec, impl Integration, raw json.RawMessage, path string) []Problem {
	problems := ValidateOptions(spec.Fields, raw, path)
	if ov, ok := impl.(OptionsValidator); ok && len(problems) == 0 {
		problems = ov.ValidateOptions(spec.Type, raw, path)
	}
	return problems
}

// CanonicalOptions re-encodes valid options: keys in field order, empty
// optional values left out. Only these bytes are stored (encoding/json
// matches keys case-insensitively, so raw bytes could hide a key).
func CanonicalOptions(fields []Field, raw json.RawMessage) (json.RawMessage, error) {
	values, ok := decodeObject(raw)
	if !ok {
		return nil, fmt.Errorf("options are not an object")
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for _, f := range fields {
		v, ps := checkField(f, values[f.Key], f.Key)
		if len(ps) > 0 {
			return nil, fmt.Errorf("option %s: %s", ps[0].Path, ps[0].Code)
		}
		if v == nil {
			continue
		}
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(f.Key)
		val, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(val)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// decodeObject reads options as an object; absent or null is empty.
func decodeObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	values := map[string]json.RawMessage{}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return values, true
	}
	if trimmed[0] != '{' || json.Unmarshal(trimmed, &values) != nil {
		return nil, false
	}
	return values, true
}

// checkField validates one value and returns it decoded (nil when absent or
// empty and optional).
func checkField(f Field, raw json.RawMessage, path string) (any, []Problem) {
	missing := func() (any, []Problem) {
		if f.Required {
			return nil, []Problem{{path, codeRequired}}
		}
		return nil, nil
	}
	if len(raw) == 0 || string(raw) == "null" {
		return missing()
	}
	bad := []Problem{{path, codeInvalidFormat}}
	switch f.Type {
	case FieldText, FieldURL, FieldSelect:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, bad
		}
		if strings.TrimSpace(s) == "" {
			return missing()
		}
		if code := checkString(f, f.Type, s); code != "" {
			return nil, []Problem{{path, code}}
		}
		return s, nil
	case FieldConnection:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, bad
		}
		if strings.TrimSpace(s) == "" {
			return missing()
		}
		if !connectionIDPattern.MatchString(s) {
			return nil, bad
		}
		return s, nil
	case FieldNumber:
		n, ok := integer(raw)
		if !ok {
			return nil, bad
		}
		if f.Min != nil && n < int64(*f.Min) || f.Max != nil && n > int64(*f.Max) {
			return nil, []Problem{{path, codeOutOfRange}}
		}
		return n, nil
	case FieldBoolean:
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return nil, bad
		}
		return b, nil
	case FieldList:
		var items []json.RawMessage
		if raw[0] != '[' || json.Unmarshal(raw, &items) != nil {
			return nil, bad
		}
		if len(items) == 0 {
			return missing()
		}
		if len(items) > f.MaxItems {
			return nil, []Problem{{path, codeTooMany}}
		}
		var problems []Problem
		out := make([]string, 0, len(items))
		seen := map[string]bool{}
		for i, item := range items {
			ip := fmt.Sprintf("%s[%d]", path, i)
			var s string
			switch {
			case json.Unmarshal(item, &s) != nil:
				problems = append(problems, Problem{ip, codeInvalidFormat})
			case strings.TrimSpace(s) == "":
				problems = append(problems, Problem{ip, codeRequired})
			case checkString(f, f.Items, s) != "":
				problems = append(problems, Problem{ip, checkString(f, f.Items, s)})
			case seen[s]:
				problems = append(problems, Problem{ip, codeDuplicate})
			}
			seen[s] = true
			out = append(out, s)
		}
		if len(problems) > 0 {
			return nil, problems
		}
		return out, nil
	}
	return nil, bad
}

// checkString checks a non-blank string as kind (text, url or select).
func checkString(f Field, kind, s string) string {
	switch kind {
	case FieldText:
		if utf8.RuneCountInString(s) > f.maxLength() {
			return codeTooLong
		}
	case FieldURL:
		switch {
		case len(s) > maxURLLength:
			return codeTooLong
		case !ASCIIHost(s):
			return codeNonASCIIHost
		case !IsWebURL(s):
			return codeInvalidURL
		}
	case FieldSelect:
		for _, c := range f.Choices {
			if c.Value == s {
				return ""
			}
		}
		return codeInvalidFormat
	}
	return ""
}

// integer reads a JSON number that is a whole number (1e1 and 3.0 are; 2.5
// is not) within the range JSON numbers hold exactly.
func integer(raw json.RawMessage) (int64, bool) {
	var n json.Number
	if raw[0] == '"' || json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	if i, err := n.Int64(); err == nil {
		return i, true
	}
	f, err := n.Float64()
	if err != nil || f != math.Trunc(f) || math.Abs(f) > 1<<53 {
		return 0, false
	}
	return int64(f), true
}

// IsWebURL accepts only absolute http/https URLs with a host, which rules out
// javascript:, data: and relative links. Config uses it for link cards too.
func IsWebURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}
