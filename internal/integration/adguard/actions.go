package adguard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dnsstats"
)

// ActionPolicy implements integration.Actor (ADR 0073, M17c).
func (AdGuard) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: pause protection for 5 min, 30 min or
// until resumed, and resume it, from the "blocked" card's last value.
func (AdGuard) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "adguard.blocked" {
		return nil
	}
	return dnsstats.BlockingTargets(last)
}

// protectionRequest is the body of POST /control/protection: protection on or
// off and, when off, the milliseconds after which it comes back (absent: until
// resumed).
type protectionRequest struct {
	Enabled  bool  `json:"enabled"`
	Duration int64 `json:"duration,omitempty"`
}

// Act implements integration.Actor with one POST /control/protection through
// the host's client (it adds the Basic header). The body is built here from
// the action name; nothing from the browser reaches AdGuard Home.
func (AdGuard) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	change, ok := dnsstats.BlockingChange(target, action)
	if !ok || card.Type != "adguard.blocked" {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := json.Marshal(protectionRequest{Enabled: change.Enabled, Duration: change.For.Milliseconds()})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("control", "protection").String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return serr
	}
	_, err = integration.ReadBody(resp, maxBodyBytes)
	return err
}
