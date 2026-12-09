package pihole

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
func (Pihole) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: pause blocking for 5 min, 30 min or
// until resumed, and resume it, from the "blocked" card's last value.
func (Pihole) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "pihole.blocked" {
		return nil
	}
	return dnsstats.BlockingTargets(last)
}

// blockingRequest is the body of POST /api/dns/blocking (Pi-hole v6): blocking
// on or off and, when off, the seconds after which it comes back (null: until
// resumed).
type blockingRequest struct {
	Blocking bool `json:"blocking"`
	Timer    *int `json:"timer"`
}

// Act implements integration.Actor with one POST /api/dns/blocking, through
// the host's client (it adds the session). The body is built here from the
// action name; nothing from the browser reaches Pi-hole.
func (Pihole) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	change, ok := dnsstats.BlockingChange(target, action)
	if !ok || card.Type != "pihole.blocked" {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	req := blockingRequest{Blocking: change.Enabled}
	if change.For > 0 {
		secs := int(change.For.Seconds())
		req.Timer = &secs
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("api", "dns", "blocking").String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(httpReq)
	if err != nil {
		return err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return serr
	}
	_, err = integration.ReadBody(resp, maxBodyBytes)
	return err
}
