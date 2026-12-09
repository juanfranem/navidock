// Package prowlarr is the built-in "Prowlarr" integration (M5f, ADR 0027):
// the health checks of a Prowlarr server and how many of its indexers are
// enabled and failing, read through its v1 API with the shared
// internal/integration/arr helper. The API key is a connection secret the
// host injects as `X-Api-Key` (ADR 0023); this package never sees it.
package prowlarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

// Prowlarr implements integration.Integration and ConnectionTester.
type Prowlarr struct{}

// New returns the Prowlarr integration.
func New() Prowlarr { return Prowlarr{} }

// Manifest implements integration.Integration.
func (Prowlarr) Manifest() integration.Manifest {
	server := func(help string) []integration.Field {
		return []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}}
	}
	i18n := arr.ConnectionI18n("Prowlarr", "http://192.168.1.10:9696")
	maps.Copy(i18n["en"], map[string]string{
		"health":           "Prowlarr: health",
		"healthHelp":       "Shows the problems Prowlarr reports (System → Status → Health); the stat is the number of warnings and errors.",
		"indexers":         "Prowlarr: indexers",
		"indexersHelp":     "Shows how many indexers are enabled and how many of them Prowlarr has paused after failures.",
		"indexers.enabled": "Enabled",
		"indexers.failing": "Failing",
	})
	maps.Copy(i18n["es"], map[string]string{
		"health":           "Prowlarr: estado",
		"healthHelp":       "Muestra las incidencias de las que avisa Prowlarr (System → Status → Health); la estadística es el número de avisos y errores.",
		"indexers":         "Prowlarr: indexadores",
		"indexersHelp":     "Muestra cuántos indexadores están activados y cuántos ha pausado Prowlarr por fallos.",
		"indexers.enabled": "Activados",
		"indexers.failing": "Con fallos",
	})
	return integration.Manifest{
		ID: "prowlarr", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
		Connection: arr.Connection(),
		Cards: []integration.CardSpec{{
			Type: "prowlarr.health", LabelKey: "health", View: "list", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: server("healthHelp"),
		}, {
			Type: "prowlarr.indexers", LabelKey: "indexers", View: "counts", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: server("indexersHelp"),
		}},
		I18n: i18n,
	}
}

// Fetch implements integration.Integration.
func (Prowlarr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	c, err := arr.NewClient(card.Connection, env, arr.APIv1)
	if err != nil {
		return integration.Value{}, err
	}
	switch card.Type {
	case "prowlarr.health":
		return c.Health(ctx)
	case "prowlarr.indexers":
		now := time.Now
		if env.Now != nil {
			now = env.Now
		}
		return indexers(ctx, c, now())
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("unknown card type %q", card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET
// /api/v1/system/status.
func (Prowlarr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	return arr.TestStatus(ctx, conn, env, arr.APIv1)
}

// indexer and status hold the IndexerResource and IndexerStatusResource
// fields the card uses (Prowlarr v1 OpenAPI).
type indexer struct {
	ID     int  `json:"id"`
	Enable bool `json:"enable"`
}

type status struct {
	IndexerID    int        `json:"indexerId"`
	DisabledTill *time.Time `json:"disabledTill"`
}

// indexers counts the enabled indexers and, of those, the ones Prowlarr
// blocks after failures right now (a status whose disabledTill is after
// now, as Prowlarr's own IndexerStatusCheck does).
func indexers(ctx context.Context, c arr.Client, now time.Time) (integration.Value, error) {
	body, err := c.Get(ctx, "indexer", nil)
	if err != nil {
		return integration.Value{}, err
	}
	var list *[]indexer
	if err := json.Unmarshal(body, &list); err != nil {
		return integration.Value{}, arr.Invalid(err)
	}
	if list == nil {
		return integration.Value{}, arr.Invalid(errors.New("no indexer array"))
	}
	body, err = c.Get(ctx, "indexerstatus", nil)
	if err != nil {
		return integration.Value{}, err
	}
	var statuses *[]status
	if err := json.Unmarshal(body, &statuses); err != nil {
		return integration.Value{}, arr.Invalid(err)
	}
	if statuses == nil {
		return integration.Value{}, arr.Invalid(errors.New("no indexer status array"))
	}
	enabled := map[int]bool{}
	for _, ix := range *list {
		if ix.Enable {
			enabled[ix.ID] = true
		}
	}
	failing := map[int]bool{}
	for _, s := range *statuses {
		if enabled[s.IndexerID] && s.DisabledTill != nil && s.DisabledTill.After(now) {
			failing[s.IndexerID] = true
		}
	}
	data := integration.CountsData{Items: []integration.CountItem{
		{LabelKey: "indexers.enabled", Value: int64(len(enabled))},
		{LabelKey: "indexers.failing", Value: int64(len(failing))},
	}}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}
