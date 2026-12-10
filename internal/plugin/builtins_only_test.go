package plugin

import (
	"encoding/json"
	"testing"
)

// M9c AC6: every key the reference marks "built-ins only" is refused when a
// plugin sets it, at its path, with unsupported_feature.

// builtinOnlySamples is a value that turns each built-ins-only key on.
var builtinOnlySamples = map[string]any{
	"private":      true,
	"category":     "media", // ADR 0070
	"origin":       "https://api.example.org",
	"testable":     true,
	"actionSwitch": true,
	"import":       "youtube-takeout",
	"search":       "aemet-municipality",
	// ADR 0060 Decision 7: a plugin never names another integration.
	"integration": "sonarr",
	// M14a1 (ADR 0062 Decision 7): the host-side sign-in of a secret.
	"userField": "user",
	"session": map[string]any{
		"login":   map[string]any{"path": "/login", "body": "form", "user": "u", "password": "p"},
		"value":   map[string]any{"from": "cookie", "names": []any{"sid"}},
		"send":    map[string]any{"in": "cookie"},
		"expired": []any{403},
	},
	// ADR 0067: a plugin cannot make viewers' browsers load images.
	"remoteImages": true,
}

func TestBuiltinsOnlyKeysAreRefused(t *testing.T) {
	ref := readReference(t)
	// Where each table's object sits in public-api.json, and its path.
	where := map[string]struct {
		path string
		obj  func(doc map[string]any) map[string]any
	}{
		"manifest":   {"manifest", func(d map[string]any) map[string]any { return d["manifest"].(map[string]any) }},
		"card":       {"manifest.cards[0]", firstCard},
		"field":      {"manifest.cards[0].fields[0]", func(d map[string]any) map[string]any { return firstCard(d)["fields"].([]any)[0].(map[string]any) }},
		"connection": {"manifest.connection", func(d map[string]any) map[string]any { return addConnection(d) }},
		"secret":     {"manifest.connection.secret", func(d map[string]any) map[string]any { return addConnection(d)["secret"].(map[string]any) }},
	}
	n := 0
	for table, w := range where {
		for _, key := range refBuiltinsOnly(t, table, ref[table]) {
			n++
			t.Run(table+"."+key, func(t *testing.T) {
				sample, ok := builtinOnlySamples[key]
				if !ok {
					t.Fatalf("no sample value for %q: add one to builtinOnlySamples", key)
				}
				var doc map[string]any
				if err := json.Unmarshal(readExample(t, "public-api.json"), &doc); err != nil {
					t.Fatal(err)
				}
				w.obj(doc)[key] = sample
				data, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				_, err = Parse(data, declarativeExpect("example/navidock-public-api", "1.0.0"))
				want := Problem{Path: w.path + "." + key, Code: CodeUnsupportedFeature}
				for _, p := range problemsOf(t, err) {
					if p == want {
						return
					}
				}
				t.Fatalf("problems = %v, want %v", err, want)
			})
		}
	}
	if n < 4 {
		t.Fatalf("only %d built-ins-only keys in the reference", n)
	}
}

// The refusal checks the decoded manifest, so key case does not get around it
// (encoding/json matches keys case-insensitively), and import is refused on
// connection fields too.
func TestBuiltinsOnlyKeysIgnoreCase(t *testing.T) {
	tests := []struct {
		name string
		edit func(m map[string]any)
		path string
	}{
		{"Private", func(m map[string]any) { m["Private"] = true }, "manifest.private"},
		{"Category", func(m map[string]any) { m["Category"] = "media" }, "manifest.category"},
		{"cards[0].Private", func(m map[string]any) { m["cards"].([]any)[0].(map[string]any)["Private"] = true }, "manifest.cards[0].private"},
		{"TESTABLE", func(m map[string]any) { addConnectionTo(m)["TESTABLE"] = true }, "manifest.connection.testable"},
		{"import on a connection field", func(m map[string]any) {
			addConnectionTo(m)["fields"].([]any)[0].(map[string]any)["Import"] = "youtube-takeout"
		}, "manifest.connection.fields[0].import"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(readExample(t, "public-api.json"), &doc); err != nil {
				t.Fatal(err)
			}
			tt.edit(doc["manifest"].(map[string]any))
			data, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(data, declarativeExpect("example/navidock-public-api", "1.0.0"))
			want := Problem{Path: tt.path, Code: CodeUnsupportedFeature}
			for _, p := range problemsOf(t, err) {
				if p == want {
					return
				}
			}
			t.Fatalf("problems = %v, want %v", err, want)
		})
	}
}

// ADR 0062 Decision 7: in "basic" and "session" are built-ins only, whatever
// else the secret says.
func TestBuiltinsOnlySecretKinds(t *testing.T) {
	for _, in := range []string{"basic", "session", "subsonic", "wslogin", "address", "Session"} {
		t.Run(in, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(readExample(t, "public-api.json"), &doc); err != nil {
				t.Fatal(err)
			}
			addConnection(doc)["secret"].(map[string]any)["in"] = in
			data, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(data, declarativeExpect("example/navidock-public-api", "1.0.0"))
			want := Problem{Path: "manifest.connection.secret.in", Code: CodeUnsupportedFeature}
			if in == "Session" {
				// Not a kind at all: the manifest check refuses it.
				want.Code = "invalid_format"
			}
			for _, p := range problemsOf(t, err) {
				if p == want {
					return
				}
			}
			t.Fatalf("problems = %v, want %v", err, want)
		})
	}
}

func addConnectionTo(m map[string]any) map[string]any {
	return addConnection(map[string]any{"manifest": m})
}

func firstCard(d map[string]any) map[string]any {
	return d["manifest"].(map[string]any)["cards"].([]any)[0].(map[string]any)
}

// addConnection gives the manifest a valid connection with a secret (once)
// and a connection field on its card, and returns the connection.
func addConnection(d map[string]any) map[string]any {
	m := d["manifest"].(map[string]any)
	if c, ok := m["connection"].(map[string]any); ok {
		return c
	}
	c := map[string]any{
		"labelKey": "card.stories",
		"urlField": "url",
		"fields":   []any{map[string]any{"key": "url", "type": "url", "labelKey": "card.stories", "required": true}},
		"secret":   map[string]any{"labelKey": "card.stories", "in": "header", "name": "X-Api-Key"},
	}
	m["connection"] = c
	return c
}
