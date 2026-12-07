// Package integrationtest has a fake integration for tests of the packages
// that use the registry (config, server).
package integrationtest

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Counter is the fake "fake.counter" card type: label (text, required),
// count (number 1–10, default 3), mode (select a|b), urls (list of url, at
// most 3); it allows the stat variant. Its extra option rule refuses a label
// starting with "bad".
type Counter struct{}

// Manifest implements integration.Integration.
func (Counter) Manifest() integration.Manifest {
	one, ten := 1, 10
	texts := map[string]string{"card": "Counter", "label": "Label", "count": "Count", "mode": "Mode", "a": "A", "b": "B", "urls": "URLs"}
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
		}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
	}
}

// Fetch implements integration.Integration with an empty list.
func (Counter) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{Data: json.RawMessage(`{"items":[]}`)}, nil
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
