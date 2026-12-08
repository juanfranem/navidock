package homeassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// services is the allow-list of ADR 0033 Q2 = B: per domain, the host
// actions offered (in this order) and the Home Assistant service each one
// calls. Every other domain, and every other action, is refused.
var services = map[string][]struct{ action, service string }{
	"switch":        toggleable,
	"light":         toggleable,
	"input_boolean": toggleable,
	"fan":           toggleable,
	"scene":         {{integration.ActionActivate, "turn_on"}},
	"script":        {{integration.ActionRun, "turn_on"}},
	"button":        {{integration.ActionPress, "press"}},
	"input_button":  {{integration.ActionPress, "press"}},
}

var toggleable = []struct{ action, service string }{
	{integration.ActionToggle, "toggle"},
	{integration.ActionTurnOn, "turn_on"},
	{integration.ActionTurnOff, "turn_off"},
}

// service returns the Home Assistant service action calls on entity id, or
// false when the pair is not in the allow-list.
func service(id, action string) (domain, svc string, ok bool) {
	if !entityID.MatchString(id) {
		return "", "", false
	}
	domain, _, _ = strings.Cut(id, ".")
	for _, s := range services[domain] {
		if s.action == action {
			return domain, s.service, true
		}
	}
	return "", "", false
}

// ActionPolicy implements integration.Actor: the write class (ADR 0033
// Q3 = A).
func (HomeAssistant) ActionPolicy() integration.ActionPolicy { return integration.ActWrite }

// Actions implements integration.Actor: the card's saved entities only, in
// their configured order, each once; last is ignored (ADR 0033 Q2 = B).
func (HomeAssistant) Actions(card integration.Card, _ *integration.Value) []integration.ActionTarget {
	var o options
	if json.Unmarshal(card.Options, &o) != nil {
		return nil
	}
	var out []integration.ActionTarget
	seen := map[string]bool{}
	for _, id := range o.Entities {
		if seen[id] || !entityID.MatchString(id) {
			continue
		}
		seen[id] = true
		domain, _, _ := strings.Cut(id, ".")
		var acts []string
		for _, s := range services[domain] {
			acts = append(acts, s.action)
		}
		if len(acts) > 0 {
			out = append(out, integration.ActionTarget{ID: id, Actions: acts})
		}
	}
	return out
}

// Act implements integration.Actor: POST /api/services/<domain>/<service>
// with exactly {"entity_id": target}. It checks the allow-list and the
// card's saved entities again (defence in depth) before any request.
func (h HomeAssistant) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	domain, svc, ok := service(target, action)
	if !ok || !slices.ContainsFunc(h.Actions(card, nil), func(t integration.ActionTarget) bool { return t.ID == target }) {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := json.Marshal(struct {
		EntityID string `json:"entity_id"`
	}{target})
	if err != nil {
		return err
	}
	u := base.JoinPath("api", "services", url.PathEscape(domain), url.PathEscape(svc))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	// The answer (the changed states) is not used: the card is fetched again.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes))
	_ = resp.Body.Close()
	return integration.StatusError(resp.StatusCode)
}
