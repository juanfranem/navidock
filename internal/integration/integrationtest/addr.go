package integrationtest

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Addr is a test-only integration whose connection secret is a whole address
// (ADR 0063): "addr.read" lists the first lines of the body Env.ReadAddress
// returns. Its connection has no fields; its card has a "connection" field and
// an optional "max" (the body limit asked of ReadAddress, 0 = the host's).
// Testing a connection reads the address and wants the body to start with
// "BEGIN:VCALENDAR". It also records the last Card and Env it was given
// (Seen), so a test can check that no address reached them.
type Addr struct{ Seen *AddrSeen }

// AddrSeen is what Addr's Fetch received, as text.
type AddrSeen struct{ Card, Env string }

// Manifest implements integration.Integration.
func (Addr) Manifest() integration.Manifest {
	zero, big := 0, 4<<20
	texts := map[string]string{"conn": "Address", "secret": "Address", "help": "The private address.", "card": "Reader", "connection": "Connection", "max": "Limit"}
	return integration.Manifest{
		ID: "addr", Version: "1.0.0", Contract: integration.ContractVersion, Private: true,
		Cards: []integration.CardSpec{{
			Type: "addr.read", LabelKey: "card", View: "list", TTL: 10 * time.Minute, W: 1, H: 1,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true},
				{Key: "max", Type: integration.FieldNumber, LabelKey: "max", Min: &zero, Max: &big},
			},
		}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
		Connection: &integration.ConnectionSpec{
			LabelKey: "conn",
			Secret:   &integration.SecretSpec{LabelKey: "secret", HelpKey: "help", In: integration.SecretInAddress},
		},
	}
}

// Fetch implements integration.Integration.
func (a Addr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if a.Seen != nil {
		a.Seen.Card = describe(card)
		a.Seen.Env = describe(struct {
			UA          string
			HasHTTP     bool
			ReadAddress bool
		}{env.UserAgent, env.HTTP != nil, env.ReadAddress != nil})
	}
	var o struct{ Max int64 }
	_ = json.Unmarshal(card.Options, &o)
	body, err := env.ReadAddress(ctx, card.Connection.ID, integration.AddressRequest{Accept: "text/calendar", MaxBytes: o.Max})
	if err != nil {
		return integration.Value{}, err
	}
	var items []map[string]string
	for _, line := range strings.Split(string(body), "\n") {
		if len(items) == 5 {
			break
		}
		items = append(items, map[string]string{"title": strings.TrimSpace(line)})
	}
	data, err := json.Marshal(map[string]any{"items": items})
	return integration.Value{Data: data}, err
}

// TestConnection implements integration.ConnectionTester.
func (Addr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	body, err := env.ReadAddress(ctx, conn.ID, integration.AddressRequest{Accept: "text/calendar"})
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(body), "BEGIN:VCALENDAR") {
		return &integration.Error{Code: integration.CodeInvalidResponse}
	}
	return nil
}

func describe(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
