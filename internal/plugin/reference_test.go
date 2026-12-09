package plugin

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// M9c AC4–AC6: docs/plugins/reference.md cannot drift from the code. Each
// table follows a "<!-- ref:<name> -->" marker; its first column holds the
// keys as inline code, compared as sets with what the loader accepts.

var referencePath = filepath.Join("..", "..", "docs", "plugins", "reference.md")

// refRow is one table row: its key (the first cell's inline code) and cells.
type refRow struct {
	key   string
	cells []string
}

var (
	refMarker  = regexp.MustCompile(`^<!-- ref:([a-z-]+) -->$`)
	inlineCode = regexp.MustCompile("^`([^`]+)`")
)

// readReference returns the rows of every marked table, by marker name.
func readReference(t *testing.T) map[string][]refRow {
	t.Helper()
	b, err := os.ReadFile(referencePath)
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string][]refRow{}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		m := refMarker.FindStringSubmatch(strings.TrimSpace(lines[i]))
		if m == nil {
			continue
		}
		name := m[1]
		if _, dup := tables[name]; dup {
			t.Errorf("reference.md: marker ref:%s twice", name)
		}
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			j++
		}
		var rows []refRow
		for n := 0; j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "|"); j, n = j+1, n+1 {
			if n < 2 { // header and separator
				continue
			}
			cells := splitRow(lines[j])
			km := inlineCode.FindStringSubmatch(cells[0])
			if km == nil {
				t.Errorf("reference.md ref:%s: row without an inline-code key: %s", name, lines[j])
				continue
			}
			rows = append(rows, refRow{key: km[1], cells: cells})
		}
		if len(rows) == 0 {
			t.Errorf("reference.md: marker ref:%s has no table", name)
		}
		tables[name] = rows
		i = j - 1
	}
	return tables
}

// splitRow splits a Markdown table row on unescaped pipes.
func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	var cells []string
	var b strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			b.WriteByte('|')
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteByte(line[i])
		}
	}
	return append(cells, strings.TrimSpace(b.String()))
}

func keysOf(rows []refRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.key)
	}
	return out
}

// sameSet reports keys missing from the docs and keys unknown to the code.
func sameSet(t *testing.T, table string, docs, code []string) {
	t.Helper()
	d, c := map[string]bool{}, map[string]bool{}
	for _, k := range docs {
		if d[k] {
			t.Errorf("ref:%s: %q listed twice", table, k)
		}
		d[k] = true
	}
	for _, k := range code {
		c[k] = true
	}
	for _, k := range slices.Sorted(maps.Keys(c)) {
		if !d[k] {
			t.Errorf("ref:%s: %q is missing from docs/plugins/reference.md", table, k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(d)) {
		if !c[k] {
			t.Errorf("ref:%s: %q in docs/plugins/reference.md is unknown to the code", table, k)
		}
	}
}

// jsonTags are the JSON names of a struct's fields ("-" left out).
func jsonTags(v any) []string {
	var out []string
	rt := reflect.TypeOf(v)
	for i := 0; i < rt.NumField(); i++ {
		name, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out = append(out, name)
		}
	}
	return out
}

// marshalledKeys are the keys json.Marshal writes for v.
func marshalledKeys(t *testing.T, v any) []string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return slices.Collect(maps.Keys(m))
}

// stringConsts returns the string constants named prefix* declared in the
// given non-test files of dir (all of them when files is empty). A constant
// set to integration.<Name> takes that constant's value.
func stringConsts(t *testing.T, dir, prefix string, files ...string) map[string]string {
	t.Helper()
	var integ map[string]string
	if filepath.Base(dir) != "integration" {
		integ = stringConsts(t, filepath.Join("..", "integration"), "")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	out := map[string]string{}
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || len(files) > 0 && !slices.Contains(files, n) {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, s := range gd.Specs {
				addConsts(out, s.(*ast.ValueSpec), prefix, integ)
			}
		}
	}
	return out
}

// addConsts adds a const spec's string constants named prefix*.
func addConsts(out map[string]string, vs *ast.ValueSpec, prefix string, integ map[string]string) {
	for i, n := range vs.Names {
		if !strings.HasPrefix(n.Name, prefix) || i >= len(vs.Values) {
			continue
		}
		switch v := vs.Values[i].(type) {
		case *ast.BasicLit:
			if v.Kind == token.STRING {
				out[n.Name], _ = strconv.Unquote(v.Value)
			}
		case *ast.SelectorExpr:
			if x, ok := v.X.(*ast.Ident); ok && x.Name == "integration" {
				out[n.Name] = integ[v.Sel.Name]
			}
		}
	}
}

func constValues(m map[string]string) []string { return slices.Collect(maps.Values(m)) }

// refBuiltinsOnly returns the keys a table's "Plugins" column marks as
// built-ins only.
func refBuiltinsOnly(t *testing.T, table string, rows []refRow) []string {
	t.Helper()
	var out []string
	for _, r := range rows {
		if len(r.cells) < 3 {
			t.Errorf("ref:%s %q: no Plugins column", table, r.key)
			continue
		}
		switch plugins := r.cells[2]; {
		case strings.HasPrefix(plugins, "built-ins only"):
			out = append(out, r.key)
		case plugins != "yes":
			t.Errorf("ref:%s %q: Plugins is %q, want yes or built-ins only", table, r.key, plugins)
		}
	}
	return out
}

func TestReferenceKeys(t *testing.T) {
	ref := readReference(t)
	cardKeys := append(marshalledKeys(t, integration.CardSpec{RemoteImages: true}), "fetch", "private") // private is omitted when false
	tests := []struct {
		table string
		code  []string
	}{
		{"envelope", append([]string{"format"}, jsonTags(envelope{})...)},
		{"permissions", permissionKeys},
		{"manifest", jsonTags(integration.Manifest{})},
		{"card", cardKeys},
		{"field", jsonTags(integration.Field{})},
		{"connection", jsonTags(integration.ConnectionSpec{})},
		{"secret", jsonTags(integration.SecretSpec{})},
		{"field-types", constValues(stringConsts(t, filepath.Join("..", "integration"), "Field", "fields.go"))},
		{"fetch", fetchKeys},
		// Expressions, plus the keys of an array mapping (compileEach).
		{"expressions", append(slices.Clone(exprKeys), "each", "max")},
		{"stat", outNames(statShape)},
	}
	for _, tt := range tests {
		sameSet(t, tt.table, keysOf(ref[tt.table]), tt.code)
	}
	sameSet(t, "envelope (topLevelKeys)", keysOf(ref["envelope"]), topLevelKeys)
	for _, table := range []string{"manifest", "card", "field", "connection", "secret"} {
		refBuiltinsOnly(t, table, ref[table])
	}
}

func outNames(fs []outField) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.name)
	}
	return out
}

// checkMarks checks a shape row's Type and Required cells.
func checkMarks(t *testing.T, table string, r refRow, f outField) {
	t.Helper()
	if len(r.cells) < 3 {
		t.Errorf("ref:%s %q: want Type and Required columns", table, r.key)
		return
	}
	typ, req := r.cells[1], r.cells[2]
	if got := strings.HasPrefix(req, "yes"); got != f.required {
		t.Errorf("ref:%s %q: Required is %q, want required=%v", table, r.key, req, f.required)
	}
	wantType := map[fieldKind]string{kText: "text", kInt: "integer", kNumber: "number", kDate: "date"}[f.kind]
	if !strings.HasPrefix(typ, wantType) {
		t.Errorf("ref:%s %q: Type is %q, want %s", table, r.key, typ, wantType)
	}
}

func TestReferenceViews(t *testing.T) {
	ref := readReference(t)
	views := pluginViews()
	for name := range ref {
		if v, ok := strings.CutPrefix(name, "view-"); ok && !slices.Contains(views, v) {
			t.Errorf("ref:%s: %s is not a plugin view", name, v)
		}
	}
	for _, v := range views {
		table := "view-" + v
		shape := shapes[v]
		rows := map[string]refRow{}
		for _, r := range ref[table] {
			rows[r.key] = r
		}
		var code []string
		for _, f := range shape.fields {
			code = append(code, f.name)
			if r, ok := rows[f.name]; ok {
				checkMarks(t, table, r, f)
			}
		}
		for _, a := range shape.arrays {
			code = append(code, a.name)
			if r, ok := rows[a.name]; ok && (len(r.cells) < 3 || !strings.HasPrefix(r.cells[1], "array") || !strings.HasPrefix(r.cells[2], "yes")) {
				t.Errorf("ref:%s %q: want Type array and Required yes", table, a.name)
			}
			for _, f := range a.fields {
				key := a.name + "[]." + f.name
				code = append(code, key)
				if r, ok := rows[key]; ok {
					checkMarks(t, table, r, f)
				}
			}
		}
		sameSet(t, table, keysOf(ref[table]), code)
	}
	rows := map[string]refRow{}
	for _, r := range ref["stat"] {
		rows[r.key] = r
	}
	for _, f := range statShape {
		if r, ok := rows[f.name]; ok {
			checkMarks(t, "stat", r, f)
		}
	}
}

func TestReferenceDeniedHeaders(t *testing.T) {
	var names, prefixes []string
	for _, k := range keysOf(readReference(t)["denied-headers"]) {
		if p, ok := strings.CutSuffix(k, "*"); ok {
			prefixes = append(prefixes, p)
		} else {
			names = append(names, k)
		}
	}
	sameSet(t, "denied-headers (names)", names, deniedHeaderNames)
	sameSet(t, "denied-headers (prefixes)", prefixes, identityPrefixes)
}

func TestReferenceCodes(t *testing.T) {
	ref := readReference(t)
	problems := constValues(stringConsts(t, ".", "Code"))
	integ := filepath.Join("..", "integration")
	problems = append(problems, constValues(stringConsts(t, integ, "Code", "check.go"))...)
	problems = append(problems, constValues(stringConsts(t, integ, "code", "fields.go"))...)
	sameSet(t, "problems", keysOf(ref["problems"]), problems)

	// Fetch errors a plugin card can show: all of them but sign_in_required,
	// which only private (built-in) integrations give, and missing_permission,
	// which only built-in code sets (ADR 0066).
	var fetchErrs []string
	for _, c := range stringConsts(t, integ, "Code", "value.go") {
		if c != integration.CodeSignInRequired && c != integration.CodeMissingPermission {
			fetchErrs = append(fetchErrs, c)
		}
	}
	sameSet(t, "value-errors", keysOf(ref["value-errors"]), fetchErrs)
}

var limitCell = regexp.MustCompile(`^(\d+)\s*(KiB|MiB|min|h|characters)?\b`)

// TestReferenceLimits: AC5, each number of ref:limits is the constant's.
func TestReferenceLimits(t *testing.T) {
	// Plugin cards are clamped by both floors; the docs state one number.
	if MinTTL != integration.MinTTL {
		t.Fatalf("plugin.MinTTL %v != integration.MinTTL %v", MinTTL, integration.MinTTL)
	}
	want := map[string]int64{
		AssetName:           MaxSize,
		"fetch":             maxFetchBlock,
		"maxBytes":          maxMaxBytes,
		"maxBytes default":  defaultMaxBytes,
		"concat":            maxConcat,
		"map":               maxEnumKeys,
		"ttlSec min":        int64(MinTTL),
		"ttlSec max":        int64(integration.MaxTTL),
		"name":              maxName,
		"text":              maxText,
		"releases":          maxReleases,
		"permissions.hosts": maxHosts,
		"installed plugins": MaxInstalled,
	}
	for _, v := range pluginViews() {
		for _, a := range shapes[v].arrays {
			want[v+"."+a.name] = int64(a.max)
		}
	}
	rows := readReference(t)["limits"]
	sameSet(t, "limits", keysOf(rows), slices.Collect(maps.Keys(want)))
	for _, r := range rows {
		w, ok := want[r.key]
		if !ok || len(r.cells) < 2 {
			continue
		}
		m := limitCell.FindStringSubmatch(r.cells[1])
		if m == nil {
			t.Errorf("ref:limits %q: no number in %q", r.key, r.cells[1])
			continue
		}
		n, _ := strconv.ParseInt(m[1], 10, 64)
		n *= limitUnits[m[2]]
		if n != w {
			t.Errorf("ref:limits %q = %q, want %d (in bytes, items or ns)", r.key, r.cells[1], w)
		}
	}
}

// limitUnits converts a ref:limits unit to bytes, items or nanoseconds.
var limitUnits = map[string]int64{
	"": 1, "characters": 1, "KiB": 1 << 10, "MiB": 1 << 20,
	"min": int64(time.Minute), "h": int64(time.Hour),
}
