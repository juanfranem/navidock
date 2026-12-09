package portainer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dockerapi"
)

// actionDeadline is how long one action may take: Docker answers a stop or
// restart only once done, after up to 10 s of grace for the container.
const actionDeadline = 30 * time.Second

// ActionDeadline implements integration.ActionDeadliner.
func (Portainer) ActionDeadline() time.Duration { return actionDeadline }

// ActionPolicy implements integration.Actor: signed-in users with the
// connection's "Allow actions" switch on (ADR 0073).
func (Portainer) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: start, stop or restart the
// containers of the "containers" card's last value by their state.
func (Portainer) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "portainer.containers" {
		return nil
	}
	return dockerapi.Targets(last)
}

// Act implements integration.Actor with one POST of
// `/api/endpoints/{environment}/docker/containers/{id}/{verb}`: the
// environment is the card's saved integer, the id a checked hex Id.
func (Portainer) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	verb, ok := dockerapi.Verb(target, action)
	if card.Type != "portainer.containers" || !ok {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var o containersOptions
	if err := json.Unmarshal(card.Options, &o); err != nil || o.Environment < 1 || o.Environment > maxEnvID {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("environment out of range")}
	}
	return dockerapi.Post(ctx, env, base.JoinPath("api", "endpoints", strconv.Itoa(o.Environment), "docker", "containers", target, verb), "")
}
