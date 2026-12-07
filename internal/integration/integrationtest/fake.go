// Package integrationtest has a fake integration for tests of the packages
// that use the registry (config, server).
package integrationtest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Counter is the fake integration. Its "fake.counter" card type has label
// (text, required), count (number 1–10, default 3), mode (select a|b), urls
// (list of url, at most 3); it allows the stat variant. Its extra option rule
// refuses a label starting with "bad".
//
// It also declares a connection (ADR 0023): a required "url" field giving the
// origin, insecureTls allowed, a header secret X-Api-Key; its "fake.conn"
// card type has a required "connection" field and an optional "limit"
// (number 1–5). Fetching a fake.conn card lists the connection it received:
// id, origin, options and "insecure" when it skips TLS checks. Testing a
// connection asks <origin>/ping for a 2xx answer.
type Counter struct{}

// Manifest implements integration.Integration.
func (Counter) Manifest() integration.Manifest {
	one, ten := 1, 10
	texts := map[string]string{"card": "Counter", "label": "Label", "count": "Count", "mode": "Mode", "a": "A", "b": "B", "urls": "URLs",
		"conn": "Fake server", "connCard": "Connected", "connection": "Connection", "url": "URL", "limit": "Limit", "apiKey": "API key"}
	five := 5
	return integration.Manifest{
		ID: "fake", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{
			Type: "fake.counter", LabelKey: "card", View: "list", Stat: true, TTL: 10 * time.Minute, W: 1, H: 1,
			Fields: []integration.Field{
				{Key: "label", Type: integration.FieldText, LabelKey: "label", Required: true},
				{Key: "count", Type: integration.FieldNumber, LabelKey: "count", Min: &one, Max: &ten, Default: json.RawMessage(`3`)},
				{Key: "mode", Type: integration.FieldSelect, LabelKey: "mode", Choices: []integration.Choice{{Value: "a", LabelKey: "a"}, {Value: "b", LabelKey: "b"}}},
				{Key: "urls", Type: integration.FieldList, LabelKey: "urls", Items: integration.FieldURL, MaxItems: 3},
			},
		}, {
			Type: "fake.conn", LabelKey: "connCard", View: "list", TTL: 10 * time.Minute, W: 1, H: 1,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &five},
			},
		}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
		Connection: &integration.ConnectionSpec{
			LabelKey:    "conn",
			Fields:      []integration.Field{{Key: "url", Type: integration.FieldURL, LabelKey: "url", Required: true}},
			URLField:    "url",
			InsecureTLS: true,
			Secret:      &integration.SecretSpec{LabelKey: "apiKey", In: integration.SecretInHeader, Name: "X-Api-Key"},
		},
	}
}

// Fetch implements integration.Integration: an empty list for fake.counter,
// the connection received for fake.conn.
func (Counter) Fetch(_ context.Context, card integration.Card, _ integration.Env) (integration.Value, error) {
	if card.Type != "fake.conn" {
		return integration.Value{Data: json.RawMessage(`{"items":[]}`)}, nil
	}
	c := card.Connection
	if c == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
	}
	items := []map[string]string{{"title": c.ID}, {"title": c.Origin}, {"title": string(c.Options)}}
	if c.InsecureTLS {
		items = append(items, map[string]string{"title": "insecure"})
	}
	data, err := json.Marshal(map[string]any{"items": items})
	return integration.Value{Data: data}, err
}

// TestConnection implements integration.ConnectionTester: GET <origin>/ping
// must answer 2xx.
func (Counter) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.Origin+"/ping", nil)
	if err != nil {
		return err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return integration.StatusError(resp.StatusCode)
}

// ValidateOptions implements integration.OptionsValidator.
func (Counter) ValidateOptions(_ string, options json.RawMessage, path string) []integration.Problem {
	var o struct{ Label string }
	if json.Unmarshal(options, &o) == nil && strings.HasPrefix(o.Label, "bad") {
		return []integration.Problem{{Path: path + ".label", Code: "invalid_format"}}
	}
	return nil
}

// Registry returns a registry with only Counter.
func Registry() *integration.Registry {
	r, err := integration.NewRegistry(Counter{})
	if err != nil {
		panic(err)
	}
	return r
}

// Catalog returns a catalog serving Registry.
func Catalog() *integration.Catalog { return integration.NewCatalog(Registry()) }
