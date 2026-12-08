package plugin

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Expression limits (ADR 0022).
const (
	maxConcat   = 8
	maxEnumKeys = 100
)

// exprKeys are the keys an object expression may have (ADR 0022 mapping
// table); each form allows only its own combination of them.
var exprKeys = []string{"path", "type", "unit", "map", "default", "const", "count", "concat"}

type exprKind int

const (
	exPtr    exprKind = iota // "/a/b"
	exConst                  // {"const": …}
	exConv                   // {"path": …, "type": …}
	exCount                  // {"count": …}
	exEnum                   // {"path": …, "map": …, "default": …}
	exConcat                 // {"concat": […]}
)

// expr is a value expression parsed once at load (ADR 0022 mapping table).
type expr struct {
	kind  exprKind
	ptr   []string // unescaped JSON Pointer tokens
	lit   any      // string or json.Number
	typ   string   // text | int | time
	unit  string   // s | ms, for time
	enum  map[string]string
	def   *string
	parts []*expr
}

// parsePointer parses an RFC 6901 JSON Pointer: "" or "/"-separated
// tokens with ~1 for "/" and ~0 for "~".
func parsePointer(s string) ([]string, bool) {
	if s == "" {
		return nil, true
	}
	if s[0] != '/' {
		return nil, false
	}
	tokens := strings.Split(s[1:], "/")
	for i, t := range tokens {
		for j := 0; j < len(t); j++ {
			if t[j] == '~' && (j+1 == len(t) || t[j+1] != '0' && t[j+1] != '1') {
				return nil, false
			}
		}
		tokens[i] = strings.ReplaceAll(strings.ReplaceAll(t, "~1", "/"), "~0", "~")
	}
	return tokens, true
}

// parseExpr parses a value expression; inConcat forbids nesting a concat
// (expression depth ≤ 2).
func parseExpr(raw json.RawMessage, inConcat bool) (*expr, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		ptr, ok := parsePointer(s)
		return &expr{kind: exPtr, ptr: ptr}, ok
	}
	obj, ok := object(raw)
	if !ok {
		return nil, false
	}
	for k := range obj {
		if !slices.Contains(exprKeys, k) {
			return nil, false
		}
	}
	pointerAt := func(key string) ([]string, bool) {
		var p string
		if json.Unmarshal(obj[key], &p) != nil {
			return nil, false
		}
		return parsePointer(p)
	}
	switch {
	case has(obj, "const"):
		if len(obj) != 1 {
			return nil, false
		}
		lit, ok := literal(obj["const"])
		return &expr{kind: exConst, lit: lit}, ok
	case has(obj, "count"):
		ptr, ok := pointerAt("count")
		return &expr{kind: exCount, ptr: ptr}, ok && len(obj) == 1
	case has(obj, "concat"):
		var parts []json.RawMessage
		if inConcat || len(obj) != 1 || json.Unmarshal(obj["concat"], &parts) != nil || len(parts) == 0 || len(parts) > maxConcat {
			return nil, false
		}
		e := &expr{kind: exConcat}
		for _, p := range parts {
			pe, ok := parseExpr(p, true)
			if !ok {
				return nil, false
			}
			e.parts = append(e.parts, pe)
		}
		return e, true
	case has(obj, "path"):
		ptr, ok := pointerAt("path")
		if !ok {
			return nil, false
		}
		return parsePathExpr(obj, ptr)
	}
	return nil, false
}

// parsePathExpr parses the {"path": …} forms: plain, with a conversion, or
// with an enum map.
func parsePathExpr(obj map[string]json.RawMessage, ptr []string) (*expr, bool) {
	e := &expr{kind: exPtr, ptr: ptr}
	switch {
	case has(obj, "map"):
		for k := range obj {
			if k != "path" && k != "map" && k != "default" {
				return nil, false
			}
		}
		e.kind = exEnum
		if json.Unmarshal(obj["map"], &e.enum) != nil || e.enum == nil || len(e.enum) > maxEnumKeys {
			return nil, false
		}
		if raw, ok := obj["default"]; ok {
			var d string
			if json.Unmarshal(raw, &d) != nil {
				return nil, false
			}
			e.def = &d
		}
	case has(obj, "type"):
		for k := range obj {
			if k != "path" && k != "type" && k != "unit" {
				return nil, false
			}
		}
		e.kind = exConv
		if json.Unmarshal(obj["type"], &e.typ) != nil || e.typ != "text" && e.typ != "int" && e.typ != "time" {
			return nil, false
		}
		if raw, ok := obj["unit"]; ok {
			if e.typ != "time" || json.Unmarshal(raw, &e.unit) != nil || e.unit != "s" && e.unit != "ms" {
				return nil, false
			}
		}
	default:
		if len(obj) != 1 {
			return nil, false
		}
	}
	return e, true
}

// literal is a const value: a string or a number.
func literal(raw json.RawMessage) (any, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	return nil, false
}

func has(obj map[string]json.RawMessage, key string) bool {
	_, ok := obj[key]
	return ok
}

// resolve follows a pointer through a decoded JSON document (numbers as
// json.Number).
func resolve(doc any, ptr []string) (any, bool) {
	for _, t := range ptr {
		switch v := doc.(type) {
		case map[string]any:
			next, ok := v[t]
			if !ok {
				return nil, false
			}
			doc = next
		case []any:
			if !isNumeric(t) {
				return nil, false
			}
			i, err := strconv.Atoi(t)
			if err != nil || i >= len(v) {
				return nil, false
			}
			doc = v[i]
		default:
			return nil, false
		}
	}
	return doc, true
}

// eval returns the expression's value in ctx, or false when it is absent.
func (e *expr) eval(ctx any) (any, bool) {
	switch e.kind {
	case exConst:
		return e.lit, true
	case exCount:
		v, _ := resolve(ctx, e.ptr)
		arr, ok := v.([]any)
		return json.Number(strconv.Itoa(len(arr))), ok
	case exConcat:
		var b strings.Builder
		for _, p := range e.parts {
			v, ok := p.eval(ctx)
			s, isText := textOf(v)
			if !ok || !isText {
				return nil, false
			}
			b.WriteString(s)
		}
		return b.String(), true
	}
	v, ok := resolve(ctx, e.ptr)
	if !ok || v == nil {
		return nil, false
	}
	switch e.kind {
	case exConv:
		switch e.typ {
		case "text":
			s, ok := textOf(v)
			return s, ok
		case "int":
			n, ok := intOf(v)
			return json.Number(strconv.FormatInt(n, 10)), ok
		default:
			return timeOf(v, e.unit)
		}
	case exEnum:
		if s, ok := textOf(v); ok {
			if m, ok := e.enum[s]; ok {
				return m, true
			}
		}
		if e.def != nil {
			return *e.def, true
		}
		return nil, false
	}
	return v, true
}

// textOf turns strings, numbers and booleans into text.
func textOf(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

// intOf rounds a number or a numeric string.
func intOf(v any) (int64, bool) {
	s, ok := v.(string)
	if n, isNum := v.(json.Number); isNum {
		s, ok = n.String(), true
	}
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.Abs(f) > 1e15 {
		return 0, false
	}
	return int64(math.Round(f)), true
}

// numberOf reads a finite number from a JSON number or numeric text, without
// rounding it (ADR 0059).
func numberOf(v any) (float64, bool) {
	s, ok := v.(string)
	if n, isNum := v.(json.Number); isNum {
		s, ok = n.String(), true
	}
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// timeOf reads RFC 3339, YYYY-MM-DD or Unix seconds/milliseconds (numbers
// or numeric strings) and returns RFC 3339. An RFC 3339 input keeps its
// offset, so a forecast date taken from it keeps the local calendar day
// (CheckValue stores time fields in UTC anyway); Unix times are UTC.
func timeOf(v any, unit string) (any, bool) {
	if s, ok := v.(string); ok {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.Format(time.RFC3339), true
		}
		if t, err := time.Parse(time.DateOnly, s); err == nil {
			return t.Format(time.RFC3339), true
		}
	}
	n, ok := intOf(v)
	if !ok {
		return nil, false
	}
	t := time.Unix(n, 0)
	if unit == "ms" {
		t = time.UnixMilli(n)
	}
	if t.Year() < 1 || t.Year() > 9999 {
		return nil, false
	}
	return t.UTC().Format(time.RFC3339), true
}
