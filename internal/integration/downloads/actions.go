package downloads

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// PostForm sends one form POST to base + path and returns the body of a 2xx
// answer, read with at most MaxBodyBytes. The values are encoded, never put in
// the path.
func PostForm(ctx context.Context, env integration.Env, base *url.URL, path string, form url.Values) ([]byte, error) {
	u := base.JoinPath(strings.Split(path, "/")...)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, serr
	}
	return integration.ReadBody(resp, MaxBodyBytes)
}

// QueueTarget is the action target of the whole queue of a client (pauseAll,
// resumeAll). It cannot collide with an item id: every id format starts with a
// pattern that "queue" does not match.
const QueueTarget = "queue"

// Targets builds the action targets of a download card from its last value
// (M17b): an item with an id that matches idFormat offers pause when active or
// queued and resume when paused; QueueTarget offers pauseAll and resumeAll
// whenever the card has a value. Pure: the browser can only act on what the
// card last served.
func Targets(last *integration.Value, idFormat *regexp.Regexp) []integration.ActionTarget {
	if last == nil {
		return nil
	}
	var d struct {
		Items []Item `json:"items"`
	}
	if json.Unmarshal(last.Data, &d) != nil {
		return nil
	}
	var out []integration.ActionTarget
	for _, it := range d.Items {
		if !idFormat.MatchString(it.ID) || it.ID == QueueTarget {
			continue
		}
		switch it.State {
		case "active", "queued":
			out = append(out, integration.ActionTarget{ID: it.ID, Actions: []string{integration.ActionPause}})
		case "paused":
			out = append(out, integration.ActionTarget{ID: it.ID, Actions: []string{integration.ActionResume}})
		}
	}
	return append(out, integration.ActionTarget{ID: QueueTarget, Actions: []string{integration.ActionPauseAll, integration.ActionResumeAll}})
}

// ValidTarget reports whether Act may act on target: the queue or an id of
// idFormat. Defence in depth: the host already checked the target against Targets.
func ValidTarget(target string, idFormat *regexp.Regexp) bool {
	return target == QueueTarget || idFormat.MatchString(target)
}
