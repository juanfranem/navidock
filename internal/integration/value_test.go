package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCheckValueList(t *testing.T) {
	long := strings.Repeat("ñ", 400)
	tests := []struct {
		name, data string
		want       string // cleaned data; "" means invalid_value
	}{
		{"valid", `{"items":[{"title":"A","url":"https://a.lan/x","source":"S","time":"2026-12-07T10:00:00+01:00","summary":"Sum"}]}`,
			`{"items":[{"title":"A","url":"https://a.lan/x","source":"S","time":"2026-12-07T09:00:00Z","summary":"Sum"}]}`},
		{"empty list", `{"items":[]}`, `{"items":[]}`},
		{"control characters and spaces", "{\"items\":[{\"title\":\"  A\\u0007B\\nC \",\"summary\":\"x\\ty\"}]}",
			"{\"items\":[{\"title\":\"AB\\nC\",\"summary\":\"xy\"}]}"},
		{"long text is truncated", `{"items":[{"title":"` + long + `","source":"` + long + `","summary":"` + long + `"}]}`,
			`{"items":[{"title":"` + long[:600] + `","source":"` + long[:200] + `","summary":"` + long[:800] + `"}]}`},
		{"unsafe or bad urls and times are dropped", `{"items":[{"title":"A","url":"javascript:alert(1)","time":"yesterday"},{"title":"B","url":"/rel"}]}`,
			`{"items":[{"title":"A"},{"title":"B"}]}`},
		{"links with user info are dropped", `{"items":[{"title":"A","url":"https://bank.example@evil.example/"}]}`,
			`{"items":[{"title":"A"}]}`},
		{"direction overrides are removed, emoji joiners kept", "{\"items\":[{\"title\":\"a\\u202eb \\ud83d\\udc68\\u200d\\ud83d\\udcbb\"}]}",
			"{\"items\":[{\"title\":\"ab 👨‍💻\"}]}"},
		{"items without a title are dropped", `{"items":[{"title":"  "},{"title":"B"}]}`, `{"items":[{"title":"B"}]}`},
		{"unknown key", `{"items":[{"title":"A","html":"<b>"}]}`, ""},
		{"unknown top-level key", `{"items":[],"extra":1}`, ""},
		{"not an object", `[1]`, ""},
		{"missing items", `{}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckValue("list", false, Value{Data: json.RawMessage(tt.data)})
			checkValueResult(t, got, err, tt.want)
		})
	}

	var items []string
	for range 60 {
		items = append(items, `{"title":"A"}`)
	}
	got, err := CheckValue("list", false, Value{Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`)})
	if err != nil || strings.Count(string(got.Data), "title") != 50 {
		t.Fatalf("60 items → %s, %v; want the first 50", got.Data, err)
	}
}

// TestCheckValueListShared runs testdata/list-cases.json, shared with the TS
// reader (views.spec.ts); same format as progress-cases.json.
func TestCheckValueListShared(t *testing.T) {
	raw, err := os.ReadFile("testdata/list-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []progressCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			texts := map[string]string{}
			for _, k := range tt.Keys {
				texts[k] = "text of " + k
			}
			got, err := CheckCardValue(CardSpec{View: "list", RemoteImages: tt.RemoteImages}, Value{Data: tt.Data}, texts)
			want := ""
			if string(tt.Want) != "null" {
				var buf bytes.Buffer
				if err := json.Compact(&buf, tt.Want); err != nil {
					t.Fatal(err)
				}
				want = buf.String()
			}
			checkValueResult(t, got, err, want)
		})
	}
}

// TestCheckValueImageShared runs testdata/image-cases.json, shared with the
// TS reader (views.spec.ts) (ADR 0047).
func TestCheckValueImageShared(t *testing.T) {
	raw, err := os.ReadFile("testdata/image-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []progressCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 5 {
		t.Fatal("no cases")
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			got, err := CheckValue("image", false, Value{Data: tt.Data, Stat: &Stat{Value: "1"}})
			want := ""
			if string(tt.Want) != "null" {
				var buf bytes.Buffer
				if err := json.Compact(&buf, tt.Want); err != nil {
					t.Fatal(err)
				}
				want = buf.String()
			}
			checkValueResult(t, got, err, want)
			if got.Stat != nil {
				t.Error("stat kept on a card type without one")
			}
		})
	}
}

// TestCheckValuePostersShared runs testdata/posters-cases.json, shared with
// the TS reader (views.spec.ts) (ADR 0064).
func TestCheckValuePostersShared(t *testing.T) {
	raw, err := os.ReadFile("testdata/posters-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []progressCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 10 {
		t.Fatal("no cases")
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			got, err := CheckValue("posters", false, Value{Data: tt.Data})
			want := ""
			if string(tt.Want) != "null" {
				var buf bytes.Buffer
				if err := json.Compact(&buf, tt.Want); err != nil {
					t.Fatal(err)
				}
				want = buf.String()
			}
			checkValueResult(t, got, err, want)
		})
	}
}

func TestCheckValuePosters(t *testing.T) {
	long := strings.Repeat("ñ", 400)
	got, err := CheckValue("posters", false, Value{Data: json.RawMessage(
		"{\"items\":[{\"title\":\" " + long + "\\u0007\",\"subtitle\":\"" + long + "\"}]}")})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[{"title":"` + long[:600] + `","subtitle":"` + long[:600] + `"}]}`
	if string(got.Data) != want {
		t.Errorf("text not cleaned and cut to 300: %s", got.Data)
	}

	got, err = CheckValue("posters", false, Value{Data: json.RawMessage(`{"items":[{"title":" "},{"title":"A","url":"https://bank.example@evil.example/","time":"2026-12-07T21:30:00+01:00"}]}`)})
	if err != nil || string(got.Data) != `{"items":[{"title":"A","time":"2026-12-07T20:30:00Z"}]}` {
		t.Errorf("blank title, link with user info, time zone → %s, %v", got.Data, err)
	}

	var items []string
	for range 30 {
		items = append(items, `{"title":"A"}`)
	}
	got, err = CheckValue("posters", false, Value{Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`)})
	if err != nil || strings.Count(string(got.Data), "title") != 24 {
		t.Fatalf("30 items → %s, %v; want the first 24", got.Data, err)
	}
	if got, err := CheckValue("posters", true, Value{Data: json.RawMessage(`{"items":[]}`), Stat: &Stat{Value: "2"}}); err != nil || got.Stat == nil {
		t.Fatalf("stat = %+v, %v", got.Stat, err)
	}
	if got, _ := CheckValue("posters", false, Value{Data: json.RawMessage(`{"items":[]}`), Stat: &Stat{Value: "2"}}); got.Stat != nil {
		t.Error("stat kept on a card type without one")
	}
}

func TestCheckValueForecast(t *testing.T) {
	day := func(extra string) string {
		return `{"date":"2026-12-07","condition":"rain","min":-2,"max":9` + extra + `}`
	}
	tests := []struct {
		name, data string
		want       string
	}{
		{"valid", `{"place":"Madrid","issuedAt":"2026-12-07T08:00:00Z","days":[` + day(`,"precipProb":40`) + `]}`,
			`{"place":"Madrid","issuedAt":"2026-12-07T08:00:00Z","days":[` + day(`,"precipProb":40`) + `]}`},
		{"integral numbers in other notation", `{"place":"M","days":[{"date":"2026-12-07","condition":"clear","min":1e1,"max":12.0}]}`,
			`{"place":"M","days":[{"date":"2026-12-07","condition":"clear","min":10,"max":12}]}`},
		{"bad issuedAt is dropped", `{"place":"M","issuedAt":"x","days":[` + day("") + `]}`, `{"place":"M","days":[` + day("") + `]}`},
		{"no days", `{"place":"M","days":[]}`, ""},
		{"bad date", `{"place":"M","days":[{"date":"2026-13-01","condition":"rain","min":1,"max":2}]}`, ""},
		{"unknown condition", `{"place":"M","days":[{"date":"2026-12-07","condition":"lluvia","min":1,"max":2}]}`, ""},
		{"temperature out of range", `{"place":"M","days":[{"date":"2026-12-07","condition":"rain","min":-131,"max":2}]}`, ""},
		{"temperature too high", `{"place":"M","days":[{"date":"2026-12-07","condition":"rain","min":1,"max":141}]}`, ""},
		{"hot day in Fahrenheit", `{"place":"M","days":[{"date":"2026-12-07","condition":"clear","min":80,"max":120}]}`,
			`{"place":"M","days":[{"date":"2026-12-07","condition":"clear","min":80,"max":120}]}`},
		{"fractional temperature", `{"place":"M","days":[{"date":"2026-12-07","condition":"rain","min":1.5,"max":2}]}`, ""},
		{"temperature as text", `{"place":"M","days":[{"date":"2026-12-07","condition":"rain","min":"1","max":2}]}`, ""},
		{"missing max", `{"place":"M","days":[{"date":"2026-12-07","condition":"rain","min":1}]}`, ""},
		{"precipitation out of range", `{"place":"M","days":[` + day(`,"precipProb":101`) + `]}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckValue("forecast", false, Value{Data: json.RawMessage(tt.data)})
			checkValueResult(t, got, err, tt.want)
		})
	}

	var days []string
	for range 9 {
		days = append(days, day(""))
	}
	got, err := CheckValue("forecast", false, Value{Data: json.RawMessage(`{"place":"M","days":[` + strings.Join(days, ",") + `]}`)})
	if err != nil || strings.Count(string(got.Data), "date") != 7 {
		t.Fatalf("9 days → %s, %v; want the first 7", got.Data, err)
	}
}

// progressCase is one entry of testdata/progress-cases.json, shared with the
// TS reader (views.spec.ts): want is the cleaned data, null for invalid_value;
// read is only for the TS side.
type progressCase struct {
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
	Want json.RawMessage `json:"want"`
	// Keys are the manifest's English text keys (list and progress titleKey).
	Keys []string `json:"keys"`
	// RemoteImages is the card type's flag (list cases, ADR 0067).
	RemoteImages bool `json:"remoteImages"`
}

func TestCheckValueProgress(t *testing.T) {
	raw, err := os.ReadFile("testdata/progress-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []progressCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			texts := map[string]string{}
			for _, k := range tt.Keys {
				texts[k] = "text of " + k
			}
			got, err := CheckValueWith("progress", false, Value{Data: tt.Data}, texts)
			want := ""
			if string(tt.Want) != "null" {
				var buf bytes.Buffer
				if err := json.Compact(&buf, tt.Want); err != nil {
					t.Fatal(err)
				}
				want = buf.String()
			}
			checkValueResult(t, got, err, want)
		})
	}

	long := strings.Repeat("ñ", 600)
	tests := []struct{ name, data, want string }{
		{"text is cleaned and cut", "{\"items\":[{\"title\":\" " + long + "\\u0007\",\"subtitle\":\"" + long + "\",\"summary\":\"" + long + "\"}]}",
			`{"items":[{"title":"` + long[:600] + `","subtitle":"` + long[:600] + `","summary":"` + long[:1000] + `"}]}`},
		{"eta is stored in UTC", `{"items":[{"title":"A","eta":"2026-12-07T21:30:00+01:00"}]}`, `{"items":[{"title":"A","eta":"2026-12-07T20:30:00Z"}]}`},
		{"links with user info are dropped", `{"items":[{"title":"A","url":"https://a.lan@evil.example/"}]}`, `{"items":[{"title":"A"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckValue("progress", false, Value{Data: json.RawMessage(tt.data)})
			checkValueResult(t, got, err, tt.want)
		})
	}

	var items []string
	for range 60 {
		items = append(items, `{"title":"A"}`)
	}
	got, err := CheckValue("progress", false, Value{Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`)})
	if err != nil || strings.Count(string(got.Data), "title") != 50 {
		t.Fatalf("60 items → %s, %v; want the first 50", got.Data, err)
	}
	if got, err := CheckValue("progress", true, Value{Data: json.RawMessage(`{"items":[]}`), Stat: &Stat{Value: "2"}}); err != nil || got.Stat == nil || got.Stat.Value != "2" {
		t.Fatalf("stat = %+v, %v", got.Stat, err)
	}
}

// statusCase is one entry of testdata/status-cases.json, shared with the
// UI's readStatus (web/src/lib/integrations/status.spec.ts). Want is the
// cleaned data, or null when the value is invalid_value.
type statusCase struct {
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
	Want json.RawMessage `json:"want"`
}

func TestCheckValueStatus(t *testing.T) {
	raw, err := os.ReadFile("testdata/status-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []statusCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			got, err := CheckValue("status", false, Value{Data: tt.Data})
			if string(tt.Want) == "null" {
				checkValueResult(t, got, err, "")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var gotV, wantV any
			if err := json.Unmarshal(got.Data, &gotV); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(tt.Want, &wantV); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotV, wantV) {
				t.Fatalf("data\n %s\nwant\n %s", got.Data, tt.Want)
			}
			// Cleaning is idempotent: the cleaned value passes unchanged.
			again, err := CheckValue("status", false, got)
			if err != nil || string(again.Data) != string(got.Data) {
				t.Fatalf("second check: %s, %v", again.Data, err)
			}
		})
	}

	var items []string
	for range 60 {
		items = append(items, `{"name":"d","state":"ok"}`)
	}
	got, err := CheckValue("status", true, Value{
		Stat: &Stat{Value: "63", Unit: "%"},
		Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`),
	})
	if err != nil || strings.Count(string(got.Data), `"name"`) != 50 || got.Stat == nil || got.Stat.Value != "63" {
		t.Fatalf("60 items → %s %+v, %v; want the first 50 and the stat", got.Data, got.Stat, err)
	}
}

// TestCheckValueEntities runs testdata/entities-cases.json, shared with the
// UI's readEntities (web/src/lib/integrations/entities.spec.ts).
func TestCheckValueEntities(t *testing.T) {
	raw, err := os.ReadFile("testdata/entities-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []statusCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			got, err := CheckValue("entities", false, Value{Data: tt.Data})
			if string(tt.Want) == "null" {
				checkValueResult(t, got, err, "")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var gotV, wantV any
			if err := json.Unmarshal(got.Data, &gotV); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(tt.Want, &wantV); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotV, wantV) {
				t.Fatalf("data\n %s\nwant\n %s", got.Data, tt.Want)
			}
			again, err := CheckValue("entities", false, got)
			if err != nil || string(again.Data) != string(got.Data) {
				t.Fatalf("second check: %s, %v", again.Data, err)
			}
		})
	}

	var items []string
	for range 60 {
		items = append(items, `{"id":"a.b","name":"n","status":"ok","kind":"sensor","icon":"generic"}`)
	}
	got, err := CheckValue("entities", true, Value{
		Stat: &Stat{Value: "21.5", Unit: "°C", Label: "Living room"},
		Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`),
	})
	if err != nil || strings.Count(string(got.Data), `"id"`) != 50 || got.Stat == nil || got.Stat.Value != "21.5" {
		t.Fatalf("60 items → %s %+v, %v; want the first 50 and the stat", got.Data, got.Stat, err)
	}
}

func TestCheckValueStat(t *testing.T) {
	data := json.RawMessage(`{"items":[]}`)
	tests := []struct {
		name    string
		allowed bool
		stat    *Stat
		want    *Stat
	}{
		{"kept", true, &Stat{Value: "24", Unit: "°C", Label: "Madrid", Condition: "clear"}, &Stat{Value: "24", Unit: "°C", Label: "Madrid", Condition: "clear"}},
		{"dropped when the card has no stat", false, &Stat{Value: "24"}, nil},
		{"empty value drops it", true, &Stat{Value: " "}, nil},
		{"truncated", true, &Stat{Value: strings.Repeat("9", 20), Unit: "1234567890", Label: strings.Repeat("l", 120)},
			&Stat{Value: strings.Repeat("9", 16), Unit: "12345678", Label: strings.Repeat("l", 100)}},
		{"unknown condition is dropped", true, &Stat{Value: "1", Condition: "sunny"}, &Stat{Value: "1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckValue("list", tt.allowed, Value{Stat: tt.stat, Data: data})
			if err != nil {
				t.Fatal(err)
			}
			if (got.Stat == nil) != (tt.want == nil) || got.Stat != nil && *got.Stat != *tt.want {
				t.Fatalf("stat %+v, want %+v", got.Stat, tt.want)
			}
		})
	}
}

func TestCheckValueUnknownView(t *testing.T) {
	_, err := CheckValue("table", false, Value{Data: json.RawMessage(`{}`)})
	checkValueResult(t, Value{}, err, "")
}

func checkValueResult(t *testing.T, got Value, err error, want string) {
	t.Helper()
	if want == "" {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeInvalidValue {
			t.Fatalf("err = %v (data %s), want invalid_value", err, got.Data)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != want {
		t.Fatalf("data\n %s\nwant\n %s", got.Data, want)
	}
}

// closeTracker records whether the body was closed.
type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error { c.closed = true; return nil }

func TestReadBody(t *testing.T) {
	for _, tt := range []struct {
		body string
		max  int64
		ok   bool
	}{
		{"hello", 5, true},
		{"hello!", 5, false},
		{"", 5, true},
	} {
		b := &closeTracker{Reader: strings.NewReader(tt.body)}
		got, err := ReadBody(&http.Response{Body: b}, tt.max)
		var e *Error
		switch {
		case tt.ok && (err != nil || string(got) != tt.body):
			t.Errorf("%q: %q, %v", tt.body, got, err)
		case !tt.ok && (!errors.As(err, &e) || e.Code != CodeInvalidResponse):
			t.Errorf("%q: err = %v, want invalid_response", tt.body, err)
		}
		if !b.closed {
			t.Errorf("%q: body not closed", tt.body)
		}
	}
}

// countsCase is one entry of testdata/counts-cases.json, shared with the
// UI's readCounts (web/src/lib/integrations/counts.spec.ts). Keys are the
// manifest's English text keys; Want is the cleaned data, or null when the
// value is invalid_value.
type countsCase struct {
	Name string          `json:"name"`
	Keys []string        `json:"keys"`
	Data json.RawMessage `json:"data"`
	Want json.RawMessage `json:"want"`
}

func TestCheckValueCounts(t *testing.T) {
	raw, err := os.ReadFile("testdata/counts-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []countsCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			texts := map[string]string{}
			for _, k := range tt.Keys {
				texts[k] = "text of " + k
			}
			got, err := CheckValueWith("counts", false, Value{Data: tt.Data}, texts)
			if string(tt.Want) == "null" {
				checkValueResult(t, got, err, "")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var gotV, wantV any
			if err := json.Unmarshal(got.Data, &gotV); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(tt.Want, &wantV); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotV, wantV) {
				t.Fatalf("data\n %s\nwant\n %s", got.Data, tt.Want)
			}
			again, err := CheckValueWith("counts", false, got, texts)
			if err != nil || string(again.Data) != string(got.Data) {
				t.Fatalf("second check: %s, %v", again.Data, err)
			}
		})
	}

	var items []string
	for range 25 {
		items = append(items, `{"label":"L","value":1}`)
	}
	got, err := CheckValue("counts", true, Value{
		Stat: &Stat{Value: "3"},
		Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`),
	})
	if err != nil || strings.Count(string(got.Data), `"label"`) != 20 || got.Stat == nil {
		t.Fatalf("25 items → %s %+v, %v; want the first 20 and the stat", got.Data, got.Stat, err)
	}

	// Plain CheckValue knows no manifest keys: label keys are dropped.
	got, err = CheckValue("counts", false, Value{Data: json.RawMessage(`{"items":[{"labelKey":"a","value":1}]}`)})
	if err != nil || string(got.Data) != `{"items":[]}` {
		t.Fatalf("CheckValue with a label key → %s, %v", got.Data, err)
	}
}
