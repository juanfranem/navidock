package plugin

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// fieldKind is how an output field's value is converted.
type fieldKind int

const (
	kText fieldKind = iota // text, links and times (CheckValue validates them)
	kDate                  // YYYY-MM-DD
	kInt
	kNumber // a finite number, not rounded
)

type outField struct {
	name     string
	kind     fieldKind
	required bool
}

type arraySpec struct {
	name   string
	max    int
	fields []outField
	// keepLast: of more elements than max, the last ones are kept (a time
	// series ends with its newest point).
	keepLast bool
}

type viewShape struct {
	fields []outField
	arrays []arraySpec
}

// shapes are the view data shapes (ADR 0017, ADR 0024) with their array limits.
var shapes = map[string]viewShape{
	"list": {arrays: []arraySpec{{name: "items", max: 50, fields: []outField{
		{name: "title", required: true}, {name: "url"}, {name: "source"}, {name: "time"}, {name: "summary"},
		{name: "level"}, {name: "timeStyle"},
	}}}},
	"forecast": {
		fields: []outField{{name: "place"}, {name: "issuedAt"}},
		arrays: []arraySpec{{name: "days", max: 7, fields: []outField{
			{name: "date", kind: kDate, required: true}, {name: "condition", required: true},
			{name: "min", kind: kInt, required: true}, {name: "max", kind: kInt, required: true},
			{name: "precipProb", kind: kInt},
		}}},
	},
	"progress": {arrays: []arraySpec{{name: "items", max: 50, fields: []outField{
		{name: "title", required: true}, {name: "subtitle"}, {name: "summary"}, {name: "url"},
		{name: "progress", kind: kInt}, {name: "state"}, {name: "eta"},
	}}}},
	// A labelKey names a text of the plugin's own manifest (ADR 0024).
	"counts": {arrays: []arraySpec{{name: "items", max: 20, fields: []outField{
		{name: "value", kind: kInt, required: true}, {name: "label"}, {name: "labelKey"}, {name: "url"},
	}}}},
	// ADR 0059: round meters. Numbers are not rounded (kNumber).
	"gauge": {arrays: []arraySpec{{name: "items", max: 8, fields: []outField{
		{name: "percent", kind: kInt, required: true}, {name: "label"}, {name: "labelKey"},
		{name: "value", kind: kNumber}, {name: "unit"}, {name: "level"},
	}}}},
	// ADR 0059: one series mapped flat; mapValue wraps it as {"series": [...]}
	// and its points keep the last `max` elements.
	"chart": {
		fields: []outField{
			{name: "label"}, {name: "labelKey"}, {name: "unit"}, {name: "min", kind: kNumber}, {name: "max", kind: kNumber},
		},
		arrays: []arraySpec{{name: "points", max: 150, keepLast: true, fields: []outField{
			{name: "t", required: true}, {name: "v", kind: kNumber, required: true},
		}}},
	},
}

// statShape is integration.Stat.
var statShape = []outField{{name: "value", required: true}, {name: "unit"}, {name: "label"}, {name: "condition"}}

type fieldMap struct {
	out outField
	e   *expr
}

type arrayMap struct {
	name     string
	each     []string
	max      int
	keepLast bool
	fields   []fieldMap
}

// objMap maps a response onto an object of the view (or the stat).
type objMap struct {
	fields []fieldMap
	arrays []arrayMap
}

// compileObject checks a "data" or "stat" mapping against its shape.
func compileObject(raw json.RawMessage, shape viewShape, path string, ps *problems) objMap {
	var m objMap
	obj, ok := object(raw)
	if !ok {
		ps.add(path, CodeInvalidFormat)
		return m
	}
	for _, k := range sortedKeys(obj) {
		if f, ok := findField(shape.fields, k); ok {
			if e, ok := compileExpr(obj[k], child(path, k), ps); ok {
				m.fields = append(m.fields, fieldMap{f, e})
			}
			continue
		}
		if a, ok := findArray(shape.arrays, k); ok {
			if am, ok := compileEach(obj[k], a, child(path, k), ps); ok {
				m.arrays = append(m.arrays, am)
			}
			continue
		}
		ps.add(child(path, k), CodeUnknownField)
	}
	for _, f := range shape.fields {
		if f.required && !has(obj, f.name) {
			ps.add(path+"."+f.name, CodeRequired)
		}
	}
	for _, a := range shape.arrays {
		if !has(obj, a.name) {
			ps.add(path+"."+a.name, CodeRequired)
		}
	}
	return m
}

// compileExpr parses one output field's expression; "each" is refused
// where the view has no array (also inside an array: nesting depth ≤ 2).
func compileExpr(raw json.RawMessage, path string, ps *problems) (*expr, bool) {
	if obj, ok := object(raw); ok && has(obj, "each") {
		ps.add(path, CodeEachNotAllowed)
		return nil, false
	}
	e, ok := parseExpr(raw, false)
	if !ok {
		ps.add(path, CodeInvalidExpression)
	}
	return e, ok
}

// compileEach checks {"each": "/p", "max": N, <item fields>}.
func compileEach(raw json.RawMessage, a arraySpec, path string, ps *problems) (arrayMap, bool) {
	am := arrayMap{name: a.name, max: a.max, keepLast: a.keepLast}
	obj, ok := object(raw)
	if !ok || !has(obj, "each") {
		ps.add(path, CodeInvalidExpression)
		return am, false
	}
	var p string
	if json.Unmarshal(obj["each"], &p) != nil {
		ps.add(path+".each", CodeInvalidExpression)
		return am, false
	}
	if am.each, ok = parsePointer(p); !ok {
		ps.add(path+".each", CodeInvalidExpression)
		return am, false
	}
	// A number "max" is the item limit; anything else is an item field
	// (forecast days have a "max" temperature).
	var limit any
	_ = json.Unmarshal(obj["max"], &limit)
	_, maxIsLimit := limit.(float64)
	if maxIsLimit {
		var n int
		if err := json.Unmarshal(obj["max"], &n); err != nil || n < 1 || n > a.max {
			ps.add(path+".max", CodeOutOfRange)
			return am, false
		}
		am.max = n
	}
	before := len(*ps)
	for _, k := range sortedKeys(obj) {
		if k == "each" || k == "max" && maxIsLimit {
			continue
		}
		f, ok := findField(a.fields, k)
		if !ok {
			ps.add(child(path, k), CodeUnknownField)
			continue
		}
		if e, ok := compileExpr(obj[k], child(path, k), ps); ok {
			am.fields = append(am.fields, fieldMap{f, e})
		}
	}
	for _, f := range a.fields {
		if f.required && (!has(obj, f.name) || f.name == "max" && maxIsLimit) {
			ps.add(path+"."+f.name, CodeRequired)
		}
	}
	return am, len(*ps) == before
}

func findField(fs []outField, name string) (outField, bool) {
	for _, f := range fs {
		if f.name == name {
			return f, true
		}
	}
	return outField{}, false
}

func findArray(as []arraySpec, name string) (arraySpec, bool) {
	for _, a := range as {
		if a.name == name {
			return a, true
		}
	}
	return arraySpec{}, false
}

// build maps doc onto the object. Absent optional fields are left out;
// array items lacking a required field are skipped.
func (m objMap) build(doc any) map[string]any {
	out := make(map[string]any, len(m.fields)+len(m.arrays))
	for _, f := range m.fields {
		if v, ok := f.value(doc); ok {
			out[f.out.name] = v
		}
	}
	for _, a := range m.arrays {
		elems, _ := resolve(doc, a.each)
		list, _ := elems.([]any)
		items := make([]map[string]any, 0, min(len(list), a.max))
		for _, el := range list {
			if len(items) == a.max && !a.keepLast {
				break
			}
			if item, ok := buildItem(a.fields, el); ok {
				items = append(items, item)
			}
		}
		if len(items) > a.max {
			items = items[len(items)-a.max:]
		}
		out[a.name] = items
	}
	return out
}

func buildItem(fields []fieldMap, el any) (map[string]any, bool) {
	item := make(map[string]any, len(fields))
	for _, f := range fields {
		v, ok := f.value(el)
		if !ok {
			if f.out.required {
				return nil, false
			}
			continue
		}
		item[f.out.name] = v
	}
	return item, true
}

// value evaluates the expression and converts it to the field's kind.
func (f fieldMap) value(ctx any) (any, bool) {
	v, ok := f.e.eval(ctx)
	if !ok {
		return nil, false
	}
	switch f.out.kind {
	case kInt:
		return intOf(v)
	case kNumber:
		return numberOf(v)
	case kDate:
		s, ok := textOf(v)
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			s = t.Format(time.DateOnly)
		}
		return s, ok
	}
	return textOf(v)
}

// mapValue builds the card's value from a decoded response.
func (c *cardFetch) mapValue(doc any) (integration.Value, error) {
	built := any(c.data.build(doc))
	if c.spec.View == "chart" {
		built = map[string]any{"series": []any{built}}
	}
	data, err := json.Marshal(built)
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: data}
	if c.stat != nil {
		s := c.stat.build(doc)
		if value, ok := s["value"].(string); ok {
			v.Stat = &integration.Stat{Value: value}
			v.Stat.Unit, _ = s["unit"].(string)
			v.Stat.Label, _ = s["label"].(string)
			v.Stat.Condition, _ = s["condition"].(string)
		}
	}
	return v, nil
}

// checkLabels checks the label mappings of a view with labels at install
// time (ADR 0024, ADR 0059): `counts` and `gauge` items, and the top-level
// fields of `chart`. label and labelKey are never both mapped, and a constant
// labelKey must be one of the plugin's English texts. A labelKey read from
// the response can only be checked per value (integration.CheckValueWith).
func checkLabels(view string, m objMap, texts map[string]string, path string, ps *problems) {
	switch view {
	case "counts", "gauge":
		for _, a := range m.arrays {
			checkLabelPair(a.fields, texts, path+"."+a.name+".labelKey", ps)
		}
	case "chart":
		checkLabelPair(m.fields, texts, path+".labelKey", ps)
	}
}

func checkLabelPair(fields []fieldMap, texts map[string]string, path string, ps *problems) {
	var label, key *expr
	for _, f := range fields {
		switch f.out.name {
		case "label":
			label = f.e
		case "labelKey":
			key = f.e
		}
	}
	if label != nil && key != nil {
		ps.add(path, CodeInvalidFormat)
		return
	}
	if key != nil && key.kind == exConst {
		s, ok := key.lit.(string)
		if _, known := texts[s]; !ok || !known {
			ps.add(path, integration.CodeMissingLabel)
		}
	}
}

// pluginViews are the host views a plugin may declare: those with a data
// shape above. A new host view is offered to plugins only once its mapping
// is added here (ADR 0042).
func pluginViews() []string {
	return slices.DeleteFunc(integration.Views(), func(v string) bool {
		_, ok := shapes[v]
		return !ok
	})
}
