package config

import (
	"context"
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

// cardDoc is a current-version document with one card.
func cardDoc(t *testing.T, card string) Document {
	t.Helper()
	doc, err := Decode(strings.NewReader(`{"version":7,"boards":[{"id":"b","slug":"home","title":"Home","sections":[` +
		`{"id":"s","title":"","span":1,"cards":[` + card + `]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

const cp = "boards[0].sections[0].cards[0]"

// plain is an integration card type without the stat summary.
type plain struct{ integrationtest.Counter }

func (plain) Manifest() integration.Manifest {
	m := integrationtest.Counter{}.Manifest()
	m.ID = "plain"
	m.Cards, m.Connection = m.Cards[:1], nil
	m.Cards[0].Type = "plain.card"
	m.Cards[0].Stat = false
	return m
}

func (plain) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, nil
}

func TestIntegrationCards(t *testing.T) {
	reg, err := integration.NewRegistry(integrationtest.Counter{}, plain{})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, card string
		want       []Problem
	}{
		{"valid", `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"A"}}`, nil},
		{"field problems at full paths", `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"count":11,"urls":["x"]}}`,
			[]Problem{{cp + ".options.label", CodeRequired}, {cp + ".options.count", CodeOutOfRange}, {cp + ".options.urls[0]", CodeInvalidURL}}},
		{"unknown option", `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"A","Label":"B"}}`,
			[]Problem{{cp + ".options", CodeUnknownField}}},
		{"integration's own rule", `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"bad one"}}`,
			[]Problem{{cp + ".options.label", CodeInvalidFormat}}},
		{"own rule skipped when fields fail", `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"bad","count":0}}`,
			[]Problem{{cp + ".options.count", CodeOutOfRange}}},
		{"unknown card of a built-in", `{"id":"c","type":"fake.nope","w":1,"h":1,"options":{}}`,
			[]Problem{{cp + ".type", CodeUnknownType}}},
		{"stat variant allowed", `{"id":"c","type":"fake.counter","w":1,"h":1,"variant":"stat","options":{"label":"A"}}`, nil},
		{"compact variant", `{"id":"c","type":"fake.counter","w":1,"h":1,"variant":"compact","options":{"label":"A"}}`, nil},
		{"tile is link-only", `{"id":"c","type":"fake.counter","w":1,"h":1,"variant":"tile","options":{"label":"A"}}`,
			[]Problem{{cp + ".variant", CodeInvalidFormat}}},
		{"stat needs a stat card", `{"id":"c","type":"plain.card","w":1,"h":1,"variant":"stat","options":{"label":"A"}}`,
			[]Problem{{cp + ".variant", CodeInvalidFormat}}},
		{"no stat on links", `{"id":"c","type":"link","w":1,"h":1,"variant":"stat","options":{"label":"A","url":"https://a.lan"}}`,
			[]Problem{{cp + ".variant", CodeInvalidFormat}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateWith(cardDoc(t, tt.card), reg); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateWithoutRegistry(t *testing.T) {
	// Without built-ins, an "<id>.<name>" card is an external plugin card.
	if got := Validate(cardDoc(t, `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"A"}}`)); got != nil {
		t.Fatalf("external card: %v", got)
	}
	want := []Problem{{cp + ".type", CodeUnknownType}}
	if got := Validate(cardDoc(t, `{"id":"c","type":"counter","w":1,"h":1,"options":{}}`)); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %v, want %v", got, want)
	}
}

func TestStoreWithIntegrations(t *testing.T) {
	dir := t.TempDir()
	file := `{"version":6,"boards":[{"id":"b","slug":"home","title":"Home","sections":[{"id":"s","title":"","span":1,"cards":[` +
		`{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"urls":[],"mode":"a","label":"A"}}]}]}]}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir, WithIntegrations(integrationtest.Catalog()))
	if err != nil {
		t.Fatal(err)
	}
	body, etag := s.Get()
	if !strings.Contains(string(body), `"options": {
                "label": "A",
                "mode": "a"
              }`) {
		t.Fatalf("options not canonical: %s", body)
	}

	doc := cardDoc(t, `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"bad"}}`)
	var ve *ValidationError
	if _, _, err := s.Replace(etag, doc); !errors.As(err, &ve) {
		t.Fatalf("Replace = %v, want a validation error", err)
	}
}

func TestV6FileLoadsUnchangedExceptVersion(t *testing.T) {
	raw, err := os.ReadFile("testdata/v6.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir, WithIntegrations(integrationtest.Catalog()))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := s.Get()
	var before, after map[string]any
	_ = json.Unmarshal(raw, &before)
	_ = json.Unmarshal(body, &after)
	if after["version"] != float64(CurrentVersion) {
		t.Fatalf("version %v", after["version"])
	}
	before["version"] = float64(CurrentVersion)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("content changed:\n%s\nfrom\n%s", body, raw)
	}
}

func TestV7FileLoadsAndSavesAsCurrentVersion(t *testing.T) {
	raw, err := os.ReadFile("testdata/v7.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir, WithIntegrations(integrationtest.Catalog()))
	if err != nil {
		t.Fatal(err)
	}
	body, etag := s.Get()
	var before, after map[string]any
	_ = json.Unmarshal(raw, &before)
	_ = json.Unmarshal(body, &after)
	if CurrentVersion != 8 || after["version"] != float64(CurrentVersion) {
		t.Fatalf("CurrentVersion %d, served version %v", CurrentVersion, after["version"])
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
	if bak, err := os.ReadFile(filepath.Join(dir, "config.v7.bak")); err != nil || string(bak) != string(raw) {
		t.Fatalf("v7 backup = %s, %v", bak, err)
	}
}

// A plugin already in the catalog at load time is external, not built in,
// when Load is told the built-in ids (M8c).
func TestStoreWithBuiltinIDs(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir, WithIntegrations(integrationtest.Catalog()), WithBuiltinIDs(nil))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	// The field schema would refuse this; external options are opaque on save.
	doc := cardDoc(t, `{"id":"c","type":"fake.counter","w":1,"h":1,"options":{"label":"bad","bogus":1}}`)
	if _, _, err := s.Replace(etag, doc); err != nil {
		t.Fatalf("Replace = %v, want the card stored as external", err)
	}

	s, err = Load(t.TempDir(), WithIntegrations(integrationtest.Catalog()), WithBuiltinIDs([]string{"fake"}))
	if err != nil {
		t.Fatal(err)
	}
	_, etag = s.Get()
	var ve *ValidationError
	if _, _, err := s.Replace(etag, doc); !errors.As(err, &ve) {
		t.Fatalf("Replace = %v, want a validation error for a built-in card", err)
	}
}
