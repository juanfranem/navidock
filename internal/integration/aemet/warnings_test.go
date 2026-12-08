package aemet

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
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
	var bomb bytes.Buffer
	zw := gzip.NewWriter(&bomb)
	_, _ = zw.Write(makeTar(t, entry{name: "z.bin", body: bytes.Repeat([]byte{0}, 1<<20)}))
	_, _ = zw.Write(bytes.Repeat([]byte{0}, maxUnpackedSize+1))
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
		{"no alerts", makeTar(t, entry{name: "readme.txt", body: []byte("x")})},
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
		{"step1-404.json", http.StatusNotFound, integration.CodeUpstreamStatus},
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
