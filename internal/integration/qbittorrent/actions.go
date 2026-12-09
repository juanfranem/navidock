package qbittorrent

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// hashFormat is a torrent's info hash: 40 hex digits (v1) or 64 (v2).
var hashFormat = regexp.MustCompile(`^(?:[0-9A-Fa-f]{40}|[0-9A-Fa-f]{64})$`)

// ActionPolicy implements integration.Actor (ADR 0073, M17b).
func (QBittorrent) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }

// Actions implements integration.Actor: pause and resume per torrent and for
// the whole queue, from the last value.
func (QBittorrent) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	if card.Type != "qbittorrent.torrents" {
		return nil
	}
	return downloads.Targets(last, hashFormat)
}

// Act implements integration.Actor. qBittorrent renamed torrents/pause and
// torrents/resume to torrents/stop and torrents/start in WebUI API 2.11
// (qBittorrent 5.0) and dropped the old names, so the server's version
// (GET app/webapiVersion) picks the path. The target goes in the form body only.
func (QBittorrent) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	refuse := func() error {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	var pause bool
	hashes := target
	switch {
	case target == downloads.QueueTarget && (action == integration.ActionPauseAll || action == integration.ActionResumeAll):
		pause, hashes = action == integration.ActionPauseAll, "all"
	case target != downloads.QueueTarget && hashFormat.MatchString(target) && (action == integration.ActionPause || action == integration.ActionResume):
		pause = action == integration.ActionPause
	default:
		return refuse()
	}
	base, err := downloads.BaseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := downloads.Get(ctx, env, base, "api/v2/app/webapiVersion", nil)
	if err != nil {
		return err
	}
	renamed, ok := renamedAPI(string(body))
	if !ok {
		return downloads.Invalid(errors.New("app/webapiVersion is not a version"))
	}
	verb := map[bool]string{true: "pause", false: "resume"}[pause]
	if renamed {
		verb = map[bool]string{true: "stop", false: "start"}[pause]
	}
	_, err = downloads.PostForm(ctx, env, base, "api/v2/torrents/"+verb, url.Values{"hashes": {hashes}})
	return err
}

// renamedAPI reports whether the WebUI API version "major.minor[.patch]" is
// 2.11 or later, where pause/resume became stop/start. ok is false when s is
// not a version.
func renamedAPI(s string) (renamed, ok bool) {
	parts := strings.Split(strings.TrimSpace(s), ".")
	if len(parts) < 2 || len(parts) > 3 {
		return false, false
	}
	var n [2]int
	for i := range n {
		v, err := strconv.Atoi(parts[i])
		if err != nil || v < 0 || v > 1000 {
			return false, false
		}
		n[i] = v
	}
	return n[0] > 2 || n[0] == 2 && n[1] >= 11, true
}
