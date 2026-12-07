// Package youtube is the built-in "YouTube" integration: the newest videos of
// the channels and playlists a card lists, read from YouTube's public feeds
// with no key (M7a, ADR 0040). Items are plain text with links (ADR 0019
// Q5 = A).
package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultBase  = "https://www.youtube.com"
	maxChannels  = 50
	defaultLimit = 15
)

// YouTube implements integration.Integration and OptionsValidator.
type YouTube struct {
	base string
}

// New returns the YouTube integration for the real service.
func New() YouTube { return newWithBase(defaultBase) }

// newWithBase points the integration at another server (tests only); user
// text never chooses the host.
func newWithBase(base string) YouTube { return YouTube{base: base} }

// Manifest implements integration.Integration.
func (YouTube) Manifest() integration.Manifest {
	one, fifty := 1, 50
	return integration.Manifest{
		ID: "youtube", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{
			Type: "youtube.videos", LabelKey: "card", View: "list", Stat: true,
			TTL: 30 * time.Minute, W: 2, H: 4,
			Fields: []integration.Field{
				{Key: "channels", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxChannels,
					LabelKey: "channels", HelpKey: "channelsHelp", Required: true},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &fifty,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
				{Key: "hideShorts", Type: integration.FieldBoolean, LabelKey: "hideShorts",
					Default: json.RawMessage("true")},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"card":         "YouTube",
				"channels":     "Channels",
				"channelsHelp": "One per line, up to 50: a channel ID (it starts with UC), a channel address (youtube.com/channel/…) or a playlist. To copy a channel ID, open the channel page, click its description, then \"Share channel\" → \"Copy channel ID\". @handles are not accepted.",
				"limit":        "Videos shown",
				"hideShorts":   "Hide Shorts",
			},
			"es": {
				"card":         "YouTube",
				"channels":     "Canales",
				"channelsHelp": "Uno por línea, hasta 50: el ID de un canal (empieza por UC), la dirección del canal (youtube.com/channel/…) o una lista de reproducción. Para copiar el ID, abre la página del canal, pulsa en su descripción y luego en «Compartir canal» → «Copiar ID del canal». No se admiten los @nombres.",
				"limit":        "Vídeos mostrados",
				"hideShorts":   "Ocultar Shorts",
			},
		},
	}
}

type options struct {
	Channels   []string `json:"channels"`
	Limit      int      `json:"limit"`
	HideShorts *bool    `json:"hideShorts"`
}

// ValidateOptions implements integration.OptionsValidator: every entry must
// name a channel or playlist feed.
func (YouTube) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	for i, s := range o.Channels {
		if _, ok := parseEntry(s); !ok {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.channels[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

// Fetch implements integration.Integration.
func (YouTube) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
}
