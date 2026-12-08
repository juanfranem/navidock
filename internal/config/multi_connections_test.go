package config

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// merger has a card with two optional connection fields that name other
// integrations (ADR 0060), like arr.upcoming.
type merger struct{ integrationtest.Counter }

func (merger) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Merged", "a": "A", "b": "B"}
	return integration.Manifest{
		ID: "merge", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{Type: "merge.card", LabelKey: "card", View: "list", W: 1, H: 1,
			Fields: []integration.Field{
				{Key: "a", Type: integration.FieldConnection, LabelKey: "a", Integration: "fake"},
				{Key: "b", Type: integration.FieldConnection, LabelKey: "b", Integration: "fixed"},
			}}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
	}
}

func (merger) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, nil
}

func mergeRegistry(t *testing.T) *integration.Registry {
	t.Helper()
	reg, err := integration.NewRegistry(integrationtest.Counter{}, fixedConn{}, merger{})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// AC2 (M12c): the connection a field names must be of the field's own
// integration.
func TestNamedConnectionReferences(t *testing.T) {
	reg := mergeRegistry(t)
	fixed := `{"id":"k2","integration":"fixed","name":"API","options":{}}`
	ext := `{"id":"k3","integration":"ext","name":"Ext","options":{}}`
	card := func(opts string) string {
		return `{"id":"c","type":"merge.card","w":1,"h":1,"options":` + opts + `}`
	}
	pa, pb := cp+".options.a", cp+".options.b"
	tests := []struct {
		name, conns, card string
		want              []Problem
	}{
		{"both fields right", nas + "," + fixed, card(`{"a":"k1","b":"k2"}`), nil},
		{"one field only", nas, card(`{"a":"k1"}`), nil},
		{"none (the card's own rule decides)", "", card(`{}`), nil},
		{"empty optional field", nas, card(`{"a":"k1","b":""}`), nil},
		{"null optional field", nas, card(`{"a":"k1","b":null}`), nil},
		{"field a names a connection of the other integration", nas + "," + fixed, card(`{"a":"k2"}`), []Problem{{pa, "unknown_connection"}}},
		{"field b names a connection of the other integration", nas + "," + fixed, card(`{"b":"k1"}`), []Problem{{pb, "unknown_connection"}}},
		{"swapped", nas + "," + fixed, card(`{"a":"k2","b":"k1"}`), []Problem{{pa, "unknown_connection"}, {pb, "unknown_connection"}}},
		{"id that does not exist", nas, card(`{"a":"zz"}`), []Problem{{pa, "unknown_connection"}}},
		{"an external connection", nas + "," + ext, card(`{"a":"k3"}`), []Problem{{pa, "unknown_connection"}}},
		{"bad id format", nas, card(`{"a":"a b"}`), []Problem{{pa, CodeInvalidFormat}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateWith(connDoc(t, tt.conns, tt.card), reg); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNamedConnectionsAreStoredCanonicalAndCannotBeRemoved(t *testing.T) {
	s, err := Load(t.TempDir(), WithIntegrations(integration.NewCatalog(mergeRegistry(t))))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	fixed := `{"id":"k2","integration":"fixed","name":"API","options":{}}`
	card := `{"id":"c","type":"merge.card","w":1,"h":1,"options":{"b":"k2","a":"k1"}}`
	body, etag, err := s.Replace(etag, connDoc(t, nas+","+fixed, card))
	if err != nil {
		t.Fatal(err)
	}
	// Keys come out in field order.
	if i, j := strings.Index(string(body), `"a": "k1"`), strings.Index(string(body), `"b": "k2"`); i < 0 || j < i {
		t.Errorf("stored: %s", body)
	}
	// An emptied field is left out of the canonical options.
	empty := `{"id":"c","type":"merge.card","w":1,"h":1,"options":{"a":"k1","b":""}}`
	body, etag, err = s.Replace(etag, connDoc(t, nas+","+fixed, empty))
	if err != nil || strings.Contains(string(body), `"b": `) {
		t.Fatalf("stored: %s, %v", body, err)
	}
	// A connection named by any such field cannot be removed.
	both := `{"id":"c","type":"merge.card","w":1,"h":1,"options":{"a":"k1","b":"k2"}}`
	if _, etag, err = s.Replace(etag, connDoc(t, nas+","+fixed, both)); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.Replace(etag, connDoc(t, nas, both))
	var ve *ValidationError
	if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Problems, []Problem{{cp + ".options.b", "unknown_connection"}}) {
		t.Fatalf("removing a used connection: %v", err)
	}
}
