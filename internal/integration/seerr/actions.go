package seerr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"

	"github.com/juanfranem/navidock/internal/integration"
)

// requestID is the form of a Seerr request id as a target: a positive integer
// without leading zeros. Nothing else is ever put in the upstream path.
var requestID = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)

// ActionPolicy implements integration.Actor (ADR 0073, M17d).
func (Seerr) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: approve or decline each request the
// "recent" card lists as pending (its items carry the request id; decided
// requests have none), from the card's last value.
func (Seerr) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "seerr.recent" || last == nil {
		return nil
	}
	var d struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if json.Unmarshal(last.Data, &d) != nil {
		return nil
	}
	var out []integration.ActionTarget
	seen := map[string]bool{}
	for _, it := range d.Items {
		if !requestID.MatchString(it.ID) || seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		out = append(out, integration.ActionTarget{ID: it.ID, Actions: []string{integration.ActionApprove, integration.ActionDecline}})
	}
	return out
}

// Act implements integration.Actor with one POST /api/v1/request/{id}/approve
// or /decline through the host's client (it adds the key). The path is built
// from a validated id and a fixed verb; the body is empty.
func (Seerr) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	verb := ""
	switch action {
	case integration.ActionApprove:
		verb = "approve"
	case integration.ActionDecline:
		verb = "decline"
	}
	if card.Type != "seerr.recent" || verb == "" || !requestID.MatchString(target) {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("api", "v1", "request", target, verb).String(), bytes.NewReader(nil))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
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
