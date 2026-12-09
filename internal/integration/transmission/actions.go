package transmission

import (
	"context"
	"fmt"
	"regexp"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// hashFormat is a torrent's hashString: 40 hex digits (v1) or 64 (v2). Only
// this form is ever sent as an id, never the numeric ids or the "recently-active"
// keyword the RPC also accepts.
var hashFormat = regexp.MustCompile(`^(?:[0-9A-Fa-f]{40}|[0-9A-Fa-f]{64})$`)

// ActionPolicy implements integration.Actor (ADR 0073, M17b).
func (Transmission) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: pause and resume per torrent and for
// the whole queue, from the last value.
func (Transmission) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "transmission.torrents" {
		return nil
	}
	return downloads.Targets(last, hashFormat)
}

// Act implements integration.Actor: one torrent-stop or torrent-start RPC
// (https://github.com/transmission/transmission/blob/main/docs/rpc-spec.md).
// A torrent is named by its hashString in "ids"; the whole queue is the call
// without "ids". The handshake of call() applies as for reads.
func (Transmission) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	method, args := "", map[string]any{}
	switch {
	case target == downloads.QueueTarget && action == integration.ActionPauseAll:
		method = "torrent-stop"
	case target == downloads.QueueTarget && action == integration.ActionResumeAll:
		method = "torrent-start"
	case target != downloads.QueueTarget && hashFormat.MatchString(target) && action == integration.ActionPause:
		method, args["ids"] = "torrent-stop", []string{target}
	case target != downloads.QueueTarget && hashFormat.MatchString(target) && action == integration.ActionResume:
		method, args["ids"] = "torrent-start", []string{target}
	default:
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	rpc, err := rpcURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, err = call(ctx, env, rpc, method, args)
	return err
}
