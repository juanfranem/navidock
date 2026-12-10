// Package truenas is the built-in "TrueNAS" integration (M19d1): pool health,
// disk state and temperature, and alerts, read over the JSON-RPC WebSocket API
// of TrueNAS 25.04 and later (ADR 0077).
//
// The host opens the socket, signs in with the API key and closes it with the
// fetch (Env.Call, secret mode "wslogin"): this package never sees the key and
// only calls read methods.
package truenas

import (
	"context"
	"errors"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// TrueNAS implements integration.Integration and ConnectionTester.
type TrueNAS struct{}

// New returns the TrueNAS integration.
func New() TrueNAS { return TrueNAS{} }

// Manifest implements integration.Integration.
func (TrueNAS) Manifest() integration.Manifest {
	one, twenty := 1, 20
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "serverHelp", Required: true}
	return integration.Manifest{
		ID: "truenas", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", Required: true, MaxLength: 100},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "apiKey", HelpKey: "apiKeyHelp",
				In: integration.SecretInWSLogin, UserField: "username",
			},
		},
		Cards: []integration.CardSpec{
			{
				Type: "truenas.pools", LabelKey: "pools", View: "status", Stat: true,
				TTL: time.Minute, W: 2, H: 2,
				Fields: []integration.Field{server},
			},
			{
				Type: "truenas.disks", LabelKey: "disks", View: "status",
				TTL: 5 * time.Minute, W: 2, H: 3,
				Fields: []integration.Field{server},
			},
			{
				// Alerts name hosts and services: private, like a log.
				Type: "truenas.alerts", LabelKey: "alerts", View: "list", Private: true,
				TTL: time.Minute, W: 2, H: 3,
				Fields: []integration.Field{
					server,
					{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", HelpKey: "limitHelp", Min: &one, Max: &twenty, Default: []byte("10")},
				},
			},
		},
		I18n: texts(),
	}
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// Fetch implements integration.Integration.
func (TrueNAS) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if env.Call == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no signed-in socket")}
	}
	switch card.Type {
	case "truenas.pools":
		return pools(ctx, env)
	case "truenas.disks":
		return disks(ctx, env)
	case "truenas.alerts":
		return alerts(ctx, card, env)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type")}
}

// TestConnection implements integration.ConnectionTester: signing in and
// asking the version passes only for an answer that has one.
func (TrueNAS) TestConnection(ctx context.Context, _ integration.Connection, env integration.Env) error {
	if env.Call == nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no signed-in socket")}
	}
	var info struct {
		Version string `json:"version"`
	}
	if err := env.Call(ctx, "system.info", nil, &info); err != nil {
		return err
	}
	if info.Version == "" {
		return invalid(errors.New("system.info has no version"))
	}
	return nil
}
