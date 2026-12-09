package config

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// optIn is a built-in whose connection has the "Allow actions" switch
// (ActOptIn, ADR 0073).
type optIn struct{ integrationtest.Counter }

func (optIn) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Card", "conn": "Conn", "connection": "Connection"}
	return integration.Manifest{
		ID: "optin", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{Type: "optin.card", LabelKey: "card", View: "list", W: 1, H: 1,
			Fields: []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true}}}},
		I18n:       map[string]map[string]string{"en": texts, "es": texts},
		Connection: &integration.ConnectionSpec{LabelKey: "conn", Origin: "https://api.example"},
	}
}
func (optIn) ActionPolicy() integration.ActionPolicy                                  { return integration.ActOptIn }
func (optIn) Actions(integration.Card, *integration.Value) []integration.ActionTarget { return nil }
func (optIn) Act(context.Context, integration.Card, string, string, integration.Env) error {
	return nil
}

func TestConnectionAllowActions(t *testing.T) {
	reg, err := integration.NewRegistry(integrationtest.Counter{}, plain{}, fixedConn{}, optIn{})
	if err != nil {
		t.Fatal(err)
	}
	c0 := "connections[0]"
	bad := []Problem{{c0 + ".allowActions", CodeInvalidFormat}}
	tests := []struct {
		name, conns string
		want        []Problem
	}{
		{"on, where the integration has the switch", `{"id":"k1","integration":"optin","name":"A","allowActions":true,"options":{}}`, nil},
		{"off, where the integration has the switch", `{"id":"k1","integration":"optin","name":"A","allowActions":false,"options":{}}`, nil},
		{"on, integration with a read-only connection", `{"id":"k1","integration":"fake","name":"A","allowActions":true,"options":{"url":"https://nas.lan"}}`, bad},
		{"on, fixed read-only connection", `{"id":"k1","integration":"fixed","name":"A","allowActions":true,"options":{}}`, bad},
		{"on, plugin connection", `{"id":"k1","integration":"myplugin","name":"A","allowActions":true,"options":{}}`, bad},
		{"off, read-only connection", `{"id":"k1","integration":"fixed","name":"A","allowActions":false,"options":{}}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateWith(connDoc(t, tt.conns, ""), reg); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStoreAllowActionsIsLeftOutWhenOff(t *testing.T) {
	reg, err := integration.NewRegistry(optIn{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := Load(t.TempDir(), WithIntegrations(integration.NewCatalog(reg)), WithBuiltinIDs([]string{"optin"}))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	off := `{"id":"k1","integration":"optin","name":"A","allowActions":false,"options":{}}`
	body, etag, err := s.Replace(etag, connDoc(t, off, ""))
	if err != nil || strings.Contains(string(body), "allowActions") {
		t.Fatalf("off is stored: %s, %v", body, err)
	}
	on := `{"id":"k1","integration":"optin","name":"A","allowActions":true,"options":{}}`
	body, _, err = s.Replace(etag, connDoc(t, on, ""))
	if err != nil || !strings.Contains(string(body), `"allowActions": true`) {
		t.Fatalf("on is not stored: %s, %v", body, err)
	}
}
