package sabnzbd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// nzoFormat is the form of a SABnzbd job id (nzo_id): "SABnzbd_nzo_" and a
// short token of letters, digits and underscores.
var nzoFormat = regexp.MustCompile(`^SABnzbd_nzo_[A-Za-z0-9_]{1,64}$`)

// ActionPolicy implements integration.Actor (ADR 0073, M17b).
func (SABnzbd) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: pause and resume per job and for the
// whole queue, from the last value.
func (SABnzbd) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "sabnzbd.queue" {
		return nil
	}
	return downloads.Targets(last, nzoFormat)
}

// Act implements integration.Actor, with SABnzbd's API
// (https://sabnzbd.org/wiki/configuration/4.5/api): mode=queue&name=pause|resume
// &value=<nzo_id> for a job, mode=pause|resume for the whole queue. SABnzbd
// answers {"status": true} when it did it. The id is a query value, encoded.
func (SABnzbd) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	q := url.Values{"output": {"json"}}
	switch {
	case target == downloads.QueueTarget && action == integration.ActionPauseAll:
		q.Set("mode", "pause")
	case target == downloads.QueueTarget && action == integration.ActionResumeAll:
		q.Set("mode", "resume")
	case nzoFormat.MatchString(target) && action == integration.ActionPause:
		q.Set("mode", "queue")
		q.Set("name", "pause")
		q.Set("value", target)
	case nzoFormat.MatchString(target) && action == integration.ActionResume:
		q.Set("mode", "queue")
		q.Set("name", "resume")
		q.Set("value", target)
	default:
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := downloads.BaseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := downloads.Get(ctx, env, base, "api", q)
	if err != nil {
		return err
	}
	var out struct {
		Status *bool  `json:"status"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Status == nil {
		return downloads.Invalid(errors.Join(err, errors.New("not a SABnzbd answer")))
	}
	if !*out.Status {
		if strings.HasPrefix(out.Error, "API Key") {
			return &integration.Error{Code: integration.CodeUpstreamUnauthorized}
		}
		return downloads.Invalid(errors.New("SABnzbd did not do it"))
	}
	return nil
}
