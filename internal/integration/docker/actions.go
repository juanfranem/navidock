package docker

import (
	"context"
	"fmt"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dockerapi"
)

// permPost names what a proxy must allow for actions: Tecnativa's narrow
// flags, or `POST=1` as the broad fallback.
const permPost = "ALLOW_START / ALLOW_STOP / ALLOW_RESTARTS (or POST)"

// actionDeadline is how long one action may take: the Engine answers a stop
// or restart only once done, after up to 10 s of grace for the container.
const actionDeadline = 30 * time.Second

// ActionDeadline implements integration.ActionDeadliner.
func (Docker) ActionDeadline() time.Duration { return actionDeadline }

// ActionPolicy implements integration.Actor: signed-in users with the
// connection's "Allow actions" switch on (ADR 0073, Q4 = B: it only works
// when the user also enabled POST on a proxy used by NaviDock alone).
func (Docker) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: start, stop or restart the
// containers of the card's last value by their state.
func (Docker) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "docker.containers" {
		return nil
	}
	return dockerapi.Targets(last)
}

// Act implements integration.Actor with one `POST /containers/{id}/{verb}`
// under the proxy's address. Id and verb are checked again before any request.
func (Docker) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	verb, ok := dockerapi.Verb(target, action)
	if card.Type != "docker.containers" || !ok {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	return dockerapi.Post(ctx, env, base.JoinPath("containers", target, verb), permPost)
}
