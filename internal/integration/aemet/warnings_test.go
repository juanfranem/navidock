package aemet

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// The fixtures are handcrafted CAP 1.2 alerts shaped like the ones of the
// AEMET OpenData "avisos_cap" endpoint (a tar of one XML file per alert).
var testNow = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

func envAt(now time.Time) integration.Env {
	e := env()
	e.Now = func() time.Time { return now }
	return e
}

type entry struct {
	name string
	body []byte
	typ  byte
}

func makeTar(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		if err := tw.WriteHeader(&tar.Header{Name: e.name, Typeflag: typ, Size: int64(len(e.body)), Mode: 0o644}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func capTar(t *testing.T, names ...string) []byte {
	t.Helper()
	var es []entry
	for _, n := range names {
		es = append(es, entry{name: "AFAZ_" + n + ".xml", body: fixture(t, n+".xml")})
	}
	return makeTar(t, es...)
}

func warningsCard(t *testing.T, a AEMET) integration.Card {
	t.Helper()
	return cardOf(t, a, "aemet.warnings", map[string]any{"area": "61"})
}

func fetchWarnings(t *testing.T, u *upstream) (integration.Value, []warningItem, error) {
	t.Helper()
	a := u.aemet()
	v, err := a.Fetch(context.Background(), warningsCard(t, a), envAt(testNow))
	if err != nil {
		return v, nil, err
	}
	var d struct {
		Items []warningItem `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return v, d.Items, nil
}

// AC5: active warnings, the level mapped, equal warnings of several zones
// merged, expired, green, cancelled ones left out, most severe first.
func TestWarningsList(t *testing.T) {
	u := newUpstream(t)
	u.contentType = "application/x-tar"
	u.raw = capTar(t, "cap-yellow", "cap-red", "cap-yellow-2", "cap-severity-only", "cap-expired", "cap-green", "cap-cancel")
	v, items, err := fetchWarnings(t, u)
	if err != nil {
		t.Fatal(err)
	}
	want := []warningItem{
		{Title: "Lluvias", Source: "Litoral gaditano", Time: "2026-12-08T05:00:00Z", Summary: "2026-12-08 06:00 → 2026-12-08 18:00", Level: "error"},
		{Title: "Aviso de viento", Source: "Estrecho", Time: "2026-12-08T02:00:00Z", Summary: "2026-12-08 03:00 → 2026-12-08 21:00", Level: "warning"},
		{Title: "Temperaturas mínimas", Source: "Sierra de Cádiz +1", Time: "2026-12-07T23:00:00Z", Summary: "2026-12-08 00:00 → 2026-12-08 23:59", Level: "info"}, //nolint:misspell // Spanish text
	}
	if !reflect.DeepEqual(items, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", items, want)
	}
	if v.Stat == nil || v.Stat.Value != "3" || v.Stat.Label != "" {
		t.Errorf("stat = %+v", v.Stat)
	}
	if _, paths := u.seen(); len(paths) != 2 || !strings.HasSuffix(paths[0], "/ultimoelaborado/area/61") {
		t.Errorf("paths = %v", paths)
	}
	if _, err := integration.CheckValueWith("list", true, v, u.aemet().Manifest().I18n["en"]); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestWarningsEmpty(t *testing.T) {
	u := newUpstream(t)
	u.raw = capTar(t, "cap-expired", "cap-green")
	v, items, err := fetchWarnings(t, u)
	if err != nil || len(items) != 0 || v.Stat == nil || v.Stat.Value != "0" {
		t.Fatalf("items %v, stat %+v, err %v", items, v.Stat, err)
	}
	if string(v.Data) != `{"items":[]}` {
		t.Errorf("data = %s", v.Data)
	}
	if _, err := integration.CheckValue("list", true, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestWarningsGzipAndSkippedFiles(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(makeTar(t,
		entry{name: "dir/", typ: tar.TypeDir},
		entry{name: "notes.txt", body: []byte("ignored")},
		entry{name: "broken.xml", body: []byte("<alert><info>")},
		entry{name: "ok.xml", body: fixture(t, "cap-red.xml")}))
	_ = zw.Close()
	u := newUpstream(t)
	u.raw = gz.Bytes()
	_, items, err := fetchWarnings(t, u)
	if err != nil || len(items) != 1 || items[0].Title != "Lluvias" {
		t.Fatalf("items %+v, err %v", items, err)
	}
}

// The archive is bounded in size, files, file size and unpacked size, and
// anything unreadable is invalid_response.
func TestWarningsLimits(t *testing.T) {
	xml := fixture(t, "cap-red.xml")
	many := make([]entry, maxEntries+1)
	for i := range many {
		many[i] = entry{name: "a.xml", body: xml}
	}
	bigFile := append([]byte("<alert>"), bytes.Repeat([]byte(" "), maxEntryBytes)...)
	// 21 files of 200 kB are each fine, together over the unpacked limit, and
	// small once compressed.
	var bomb bytes.Buffer
	zw := gzip.NewWriter(&bomb)
	var fat []entry
	for i := 0; i < 21; i++ {
		fat = append(fat, entry{name: "f.xml", body: append([]byte("<alert>"), bytes.Repeat([]byte(" "), 200<<10)...)})
	}
	_, _ = zw.Write(makeTar(t, fat...))
	_ = zw.Close()
	tests := []struct {
		name string
		body []byte
	}{
		{"too many files", makeTar(t, many...)},
		{"file too large", makeTar(t, entry{name: "big.xml", body: bigFile})},
		{"archive too large", append(makeTar(t, entry{name: "a.xml", body: xml}), bytes.Repeat([]byte{0}, maxArchiveBytes)...)},
		{"unpacks too large", bomb.Bytes()},
		{"not a tar", []byte("this is not an archive at all, just text that is longer than a tar block....................................................................................................................................................................................................................................................................................................................................................................................................................................................................................................................................................")},
		{"only unreadable alerts", makeTar(t, entry{name: "a.xml", body: []byte("<alert>")})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.raw = tt.body
			if _, _, err := fetchWarnings(t, u); code(err) != integration.CodeInvalidResponse {
				t.Errorf("err = %v, want invalid_response", err)
			}
		})
	}
}

func TestWarningsErrorsAndOptions(t *testing.T) {
	for _, tt := range []struct {
		fixture string
		status  int
		code    string
	}{
		{"step1-401.json", http.StatusUnauthorized, integration.CodeUpstreamUnauthorized},
		{"step1-429.json", http.StatusTooManyRequests, integration.CodeUpstreamRateLimited},
	} {
		u := newUpstream(t)
		u.step1, u.status = tt.fixture, tt.status
		if _, _, err := fetchWarnings(t, u); code(err) != tt.code {
			t.Errorf("%s: err = %v, want %s", tt.fixture, err, tt.code)
		}
	}
	a := New()
	if _, err := integration.NewRegistry(a); err != nil {
		t.Fatal(err)
	}
	spec := a.Manifest().Cards[2]
	if spec.Type != "aemet.warnings" || spec.View != "list" || !spec.Stat || len(spec.Fields[1].Choices) != 20 {
		t.Fatalf("card = %+v", spec)
	}
	for opts, want := range map[string]int{
		`{"connection":"k1","area":"esp"}`:  0,
		`{"connection":"k1","area":"72"}`:   0,
		`{"connection":"k1"}`:               1, // required (the form fills the default)
		`{"connection":"k1","area":"99"}`:   1,
		`{"connection":"k1","area":"../x"}`: 1,
	} {
		if got := integration.CheckCardOptions(spec, a, json.RawMessage(opts), "o"); len(got) != want {
			t.Errorf("%s: problems = %v", opts, got)
		}
	}
	// The card cannot be fetched without an area.
	u := newUpstream(t)
	b := u.aemet()
	if _, err := b.Fetch(context.Background(), cardOf(t, b, "aemet.warnings", map[string]any{}), envAt(testNow)); code(err) != integration.CodeNotConfigured {
		t.Errorf("no area: err = %v", err)
	}
	if _, paths := u.seen(); len(paths) != 0 {
		t.Errorf("requests = %v, want none", paths)
	}
}

func TestEveryTextExistsInBothLanguages(t *testing.T) {
	m := New().Manifest()
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("en has %d texts, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for k := range m.I18n["en"] {
		if m.I18n["es"][k] == "" {
			t.Errorf("no es text for %q", k)
		}
	}
	for c := range conditionNames {
		if m.I18n["en"]["cond."+c] != conditionNames[c] {
			t.Errorf("cond.%s: %q vs %q", c, m.I18n["en"]["cond."+c], conditionNames[c])
		}
	}
}

// An archive with no alert files is "no warnings", not an error; only files
// that cannot be read at all are.
func TestWarningsNoFilesIsEmpty(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty tar":     makeTar(t),
		"empty body":    {},
		"no xml in tar": makeTar(t, entry{name: "readme.txt", body: []byte("x")}),
		"only a folder": makeTar(t, entry{name: "dir/", typ: tar.TypeDir}),
	} {
		u := newUpstream(t)
		u.raw = body
		if body != nil && len(body) == 0 {
			u.raw = []byte{}
		}
		v, items, err := fetchWarnings(t, u)
		if err != nil || len(items) != 0 || v.Stat == nil || v.Stat.Value != "0" {
			t.Errorf("%s: items %v, stat %+v, err %v", name, items, v.Stat, err)
		}
	}
}

// AEMET answers "no data" (404) when an area has no warnings: an empty list
// for this card only.
func TestWarningsNoDataIsEmpty(t *testing.T) {
	u := newUpstream(t)
	u.step1, u.status = "step1-404.json", http.StatusNotFound
	v, items, err := fetchWarnings(t, u)
	if err != nil || len(items) != 0 || v.Stat == nil || v.Stat.Value != "0" {
		t.Fatalf("items %v, stat %+v, err %v", items, v.Stat, err)
	}
	if _, paths := u.seen(); len(paths) != 1 {
		t.Errorf("requests = %v, want step 1 only", paths)
	}
	// Other cards keep the error.
	a := u.aemet()
	if _, err := a.Fetch(context.Background(), cardOf(t, a, "aemet.hourly", map[string]any{"municipality": "11012"}), env()); code(err) != integration.CodeUpstreamStatus {
		t.Errorf("hourly: err = %v, want upstream_status", err)
	}
}

// tarBlock is a ustar header block of 512 bytes, built by hand so a test can
// make what tar.Writer will not.
func tarBlock(name string, typeflag byte, size int) []byte {
	h := make([]byte, 512)
	copy(h[0:], name)
	copy(h[100:], "0000644\x00")
	copy(h[108:], "0000000\x00")
	copy(h[116:], "0000000\x00")
	copy(h[124:], fmt.Sprintf("%011o\x00", size))
	copy(h[136:], "00000000000\x00")
	copy(h[148:], "        ")
	h[156] = typeflag
	copy(h[257:], "ustar\x0000")
	sum := 0
	for _, c := range h {
		sum += int(c)
	}
	copy(h[148:], fmt.Sprintf("%06o\x00 ", sum))
	return h
}

func padded(b []byte) []byte {
	if r := len(b) % 512; r != 0 {
		b = append(b, make([]byte, 512-r)...)
	}
	return b
}

// paxRecord is "<length> key=value\n", the length counting itself.
func paxRecord(k, v string) string {
	rest := " " + k + "=" + v + "\n"
	n := len(rest) + 1
	if len(fmt.Sprint(n))+len(rest) != n {
		n = len(rest) + 2
	}
	return fmt.Sprint(n) + rest
}

// A PAX sparse entry would unpack into zeros that the stream limit never
// sees: such entries are refused, even a small one.
func TestWarningsSparseEntriesAreRefused(t *testing.T) {
	pax := paxRecord("GNU.sparse.major", "1") + paxRecord("GNU.sparse.minor", "0") +
		paxRecord("GNU.sparse.name", "s.xml") + paxRecord("GNU.sparse.realsize", "100")
	var b bytes.Buffer
	b.Write(tarBlock("PaxHeaders/s.xml", 'x', len(pax)))
	b.Write(padded([]byte(pax)))
	b.Write(tarBlock("GNUSparseFile.0/s.xml", '0', 512))
	b.Write(padded([]byte("0\n"))) // the sparse map: no data regions
	b.Write(make([]byte, 1024))
	// The reader accepts it as a 100-byte file of zeros (it parses the map)...
	tr := tar.NewReader(bytes.NewReader(b.Bytes()))
	h, err := tr.Next()
	if err != nil || h.Size != 100 || h.PAXRecords["GNU.sparse.realsize"] != "100" {
		t.Fatalf("the hand-made archive is not a sparse one: %+v, %v", h, err)
	}
	// ...and unpack refuses it.
	if _, err := unpack(b.Bytes()); code(err) != integration.CodeInvalidResponse {
		t.Errorf("PAX sparse entry: err = %v, want invalid_response", err)
	}
	// A GNU sparse type flag is refused too.
	var g bytes.Buffer
	g.Write(tarBlock("s.xml", tar.TypeGNUSparse, 0))
	g.Write(make([]byte, 1024))
	if _, err := unpack(g.Bytes()); code(err) != integration.CodeInvalidResponse {
		t.Errorf("GNU sparse entry: err = %v, want invalid_response", err)
	}
}

// The list is cut at 50 items, the most severe first, and the stat keeps the
// real number.
func TestWarningsAreCapped(t *testing.T) {
	var es []entry
	for i := 0; i < 70; i++ {
		x := strings.ReplaceAll(string(fixture(t, "cap-yellow.xml")), "Temperaturas mínimas", "Fenomeno "+strings.Repeat("x", i%7)+string(rune('A'+i%26))+string(rune('a'+i/26))) //nolint:misspell // Spanish text
		es = append(es, entry{name: "w.xml", body: []byte(x)})
	}
	es = append(es, entry{name: "red.xml", body: fixture(t, "cap-red.xml")})
	u := newUpstream(t)
	u.raw = makeTar(t, es...)
	v, items, err := fetchWarnings(t, u)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != maxWarnings || items[0].Level != "error" {
		t.Errorf("items = %d, first level %q", len(items), items[0].Level)
	}
	if v.Stat.Value != "71" {
		t.Errorf("stat = %q, want the real count 71", v.Stat.Value)
	}
	if _, err := integration.CheckValueWith("list", true, v, u.aemet().Manifest().I18n["en"]); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}
