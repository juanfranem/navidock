package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// fixedConn is an integration whose connection has a fixed upstream origin
// (no insecureTls), like AEMET.
type fixedConn struct{ integrationtest.Counter }

func (fixedConn) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Card", "conn": "Conn", "connection": "Connection"}
	return integration.Manifest{
		ID: "fixed", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{Type: "fixed.card", LabelKey: "card", View: "list", W: 1, H: 1,
			Fields: []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true}}}},
		I18n:       map[string]map[string]string{"en": texts, "es": texts},
		Connection: &integration.ConnectionSpec{LabelKey: "conn", Origin: "https://api.example"},
	}
}

func connRegistry(t *testing.T) *integration.Registry {
	t.Helper()
	reg, err := integration.NewRegistry(integrationtest.Counter{}, plain{}, fixedConn{})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// connDoc is a current-version document with the given connections and the
// cards of one section.
func connDoc(t *testing.T, conns, cards string) Document {
	t.Helper()
	doc, err := Decode(strings.NewReader(connJSON(conns, cards)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func connJSON(conns, cards string) string {
	return fmt.Sprintf(`{"version":%d,"connections":[%s],"boards":[{"id":"b","slug":"home","title":"Home","sections":[`+
		`{"id":"s","title":"","span":1,"cards":[%s]}]}]}`, CurrentVersion, conns, cards)
}

const nas = `{"id":"k1","integration":"fake","name":"NAS","options":{"url":"https://nas.lan"}}`

func TestConnections(t *testing.T) {
	reg := connRegistry(t)
	c0 := "connections[0]"
	big := `{"a":"` + strings.Repeat("x", MaxExternalOptions) + `"}`
	many := strings.TrimSuffix(strings.Repeat(`{"id":"x","integration":"ext","name":"X","options":{}},`, MaxConnections+1), ",")
	tests := []struct {
		name, conns string
		want        []Problem
	}{
		{"valid", nas, nil},
		{"valid with insecureTls", `{"id":"k1","integration":"fake","name":"NAS","insecureTls":true,"options":{"url":"https://nas.lan"}}`, nil},
		{"fixed origin, no options", `{"id":"k1","integration":"fixed","name":"API","options":{}}`, nil},
		{"absent options are empty", `{"id":"k1","integration":"fixed","name":"API"}`, nil},
		{"bad id", `{"id":"k.1","integration":"fixed","name":"A","options":{}}`, []Problem{{c0 + ".id", CodeInvalidFormat}}},
		{"duplicate id", nas + "," + nas, []Problem{{"connections[1].id", CodeDuplicate}}},
		{"bad integration id", `{"id":"k1","integration":"Fake","name":"A","options":{}}`, []Problem{{c0 + ".integration", CodeInvalidFormat}}},
		{"name required", `{"id":"k1","integration":"fixed","name":" ","options":{}}`, []Problem{{c0 + ".name", CodeRequired}}},
		{"name too long", `{"id":"k1","integration":"fixed","name":"` + strings.Repeat("n", 101) + `","options":{}}`, []Problem{{c0 + ".name", CodeTooLong}}},
		{"options by the spec's fields", `{"id":"k1","integration":"fake","name":"A","options":{"url":"ftp://nas"}}`, []Problem{{c0 + ".options.url", CodeInvalidURL}}},
		{"required option", `{"id":"k1","integration":"fake","name":"A","options":{}}`, []Problem{{c0 + ".options.url", CodeRequired}}},
		{"unknown option", `{"id":"k1","integration":"fake","name":"A","options":{"url":"https://a.lan","URL":"x"}}`, []Problem{{c0 + ".options", CodeUnknownField}}},
		{"options not an object", `{"id":"k1","integration":"fake","name":"A","options":[1]}`, []Problem{{c0 + ".options", CodeInvalidFormat}}},
		{"insecureTls not allowed", `{"id":"k1","integration":"fixed","name":"A","insecureTls":true,"options":{}}`, []Problem{{c0 + ".insecureTls", CodeInvalidFormat}}},
		{"built-in without a connection spec", `{"id":"k1","integration":"plain","name":"A","options":{}}`, []Problem{{c0 + ".integration", CodeUnknownType}}},
		{"external connection", `{"id":"k1","integration":"ext","name":"A","insecureTls":true,"options":{"b":[1,{"c":null}],"a":"x"}}`, nil},
		{"external options not an object", `{"id":"k1","integration":"ext","name":"A","options":"x"}`, []Problem{{c0 + ".options", CodeInvalidFormat}}},
		{"external options absent", `{"id":"k1","integration":"ext","name":"A"}`, []Problem{{c0 + ".options", CodeInvalidFormat}}},
		{"external options too large", `{"id":"k1","integration":"ext","name":"A","options":` + big + `}`, []Problem{{c0 + ".options", CodeTooLong}}},
		{"external options too deep", `{"id":"k1","integration":"ext","name":"A","options":` + strings.Repeat(`{"a":`, 17) + `1` + strings.Repeat(`}`, 17) + `}`,
			[]Problem{{c0 + ".options", CodeInvalidFormat}}},
		{"too many", many, []Problem{{"connections", CodeTooMany}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateWith(connDoc(t, tt.conns, ""), reg)
			if tt.name == "too many" {
				got = got[:1] // and the duplicate ids
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConnectionIDsHaveTheirOwnNamespace(t *testing.T) {
	// A connection id may equal a board, section or card id.
	conn := `{"id":"b","integration":"fixed","name":"A","options":{}}`
	if got := ValidateWith(connDoc(t, conn, `{"id":"s1","type":"fixed.card","w":1,"h":1,"options":{"connection":"b"}}`), connRegistry(t)); got != nil {
		t.Fatalf("problems %v", got)
	}
}

func TestCardConnectionReferences(t *testing.T) {
	reg := connRegistry(t)
	card := func(id string) string {
		return `{"id":"c","type":"fake.conn","w":1,"h":1,"options":{"connection":"` + id + `"}}`
	}
	fixed := `{"id":"k2","integration":"fixed","name":"API","options":{}}`
	ext := `{"id":"k3","integration":"ext","name":"Ext","options":{}}`
	bad := []Problem{{cp + ".options.connection", "unknown_connection"}}
	tests := []struct {
		name, conns, card string
		want              []Problem
	}{
		{"same integration", nas, card("k1"), nil},
		{"missing id", nas, card("zz"), bad},
		{"no connections at all", "", card("k1"), bad},
		{"another integration's connection", nas + "," + fixed, card("k2"), bad},
		{"an external connection", nas + "," + ext, card("k3"), bad},
		{"field problem first", nas, `{"id":"c","type":"fake.conn","w":1,"h":1,"options":{"connection":"a b"}}`,
			[]Problem{{cp + ".options.connection", CodeInvalidFormat}}},
		{"external cards are not checked", "", `{"id":"c","type":"ext.card","w":1,"h":1,"options":{"connection":"zz"}}`, nil},
		{"invalid connection still referenced by id", `{"id":"k1","integration":"fake","name":"","options":{"url":"https://nas.lan"}}`, card("k1"),
			[]Problem{{"connections[0].name", CodeRequired}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateWith(connDoc(t, tt.conns, tt.card), reg); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStoreConnections(t *testing.T) {
	dir := t.TempDir()
	reg := connRegistry(t)
	s, err := Load(dir, WithIntegrations(integration.NewCatalog(reg)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	conns := `{"id":"k1","integration":"fake","name":"NAS","insecureTls":false,"options":{"url":"https://nas.lan"}},` +
		`{"id":"k2","integration":"fixed","name":"API"},` +
		`{"id":"k3","integration":"ext","name":"Ext","insecureTls":true,"options":{"z":1,"a":{"y":2,"b":1.50}}}`
	card := `{"id":"c","type":"fake.conn","w":1,"h":1,"options":{"limit":2,"connection":"k1"}}`
	body, etag, err := s.Replace(etag, connDoc(t, conns, card))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Connections []map[string]json.RawMessage `json:"connections"`
	}
	if err := json.Unmarshal(body, &got); err != nil || len(got.Connections) != 3 {
		t.Fatalf("%v: %s", err, body)
	}
	if _, ok := got.Connections[0]["insecureTls"]; ok {
		t.Error("insecureTls: false is stored")
	}
	for i, want := range []string{`{"url":"https://nas.lan"}`, `{}`, `{"a":{"b":1.50,"y":2},"z":1}`} {
		var compact strings.Builder
		_ = json.NewEncoder(&compact).Encode(got.Connections[i]["options"])
		if opts := strings.TrimSpace(compact.String()); opts != want {
			t.Errorf("connections[%d].options = %s, want %s", i, opts, want)
		}
	}
	if !strings.Contains(string(body), `"insecureTls": true`) || !strings.Contains(string(body), `"connection": "k1",`) {
		t.Errorf("stored: %s", body)
	}

	// A connection still used by a card cannot be removed.
	_, _, err = s.Replace(etag, connDoc(t, `{"id":"k2","integration":"fixed","name":"API"}`, card))
	var ve *ValidationError
	if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Problems, []Problem{{cp + ".options.connection", "unknown_connection"}}) {
		t.Fatalf("removing a used connection: %v", err)
	}

	// Empty connections are left out.
	body, _, err = s.Replace(etag, connDoc(t, "", ""))
	if err != nil || strings.Contains(string(body), "connections") {
		t.Fatalf("empty connections stored: %s, %v", body, err)
	}
}

func TestVersionFixturesLoadAndSaveAsCurrentVersion(t *testing.T) {
	for _, v := range []int{7, 8, 13} {
		t.Run(fmt.Sprintf("v%d", v), func(t *testing.T) {
			raw, err := os.ReadFile(fmt.Sprintf("testdata/v%d.json", v))
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := Load(dir, WithIntegrations(integrationtest.Catalog()), WithBuiltinIDs([]string{"fake"}))
			if err != nil {
				t.Fatal(err)
			}
			body, etag := s.Get()
			var before, after map[string]any
			_ = json.Unmarshal(raw, &before)
			_ = json.Unmarshal(body, &after)
			if before["version"] != float64(v) || after["version"] != float64(CurrentVersion) || v >= CurrentVersion {
				t.Fatalf("fixture version %v, served version %v, current %d", before["version"], after["version"], CurrentVersion)
			}
			before["version"] = float64(CurrentVersion)
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("content changed:\n%s\nfrom\n%s", body, raw)
			}
			doc, err := Decode(strings.NewReader(string(body)))
			if err != nil {
				t.Fatal(err)
			}
			saved, _, err := s.Replace(etag, doc)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(saved), fmt.Sprintf(`"version": %d`, CurrentVersion)) {
				t.Fatalf("saved as %s", saved)
			}
			if bak, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("config.v%d.bak", v))); err != nil || string(bak) != string(raw) {
				t.Fatalf("v%d backup = %s, %v", v, bak, err)
			}
		})
	}
}
