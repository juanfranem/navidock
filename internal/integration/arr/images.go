package arr

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// Covers (ADR 0064 Decision 5): an item's cover is a card image reference
// `card-image:<prefix>-<id>`; the host fetches it from the app's own MediaCover
// files through the connection (ADR 0061 Q5 = A). The id is the only part of
// the address that comes from the app, and only as a number: no `url` or
// `remoteUrl` of a MediaCover resource is ever read.

// idPattern is an app id: a positive integer below 10^10, no sign, no leading
// zero.
var idPattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

const imageRef = "card-image:"

// CardImage is the reference to the cover of the item whose id is raw (a JSON
// number) for targets named prefix ("series", "movie", "album"), or "" when
// raw is not a positive integer below 10^10.
func CardImage(prefix string, raw json.RawMessage) string {
	id := strings.TrimSpace(string(raw))
	if !idPattern.MatchString(id) {
		return ""
	}
	return imageRef + prefix + "-" + id
}

// ImageTargets returns the targets `<prefix>-<id>` that the items of the last
// value of a queue or calendar card reference, each checked again and once.
func ImageTargets(last *integration.Value, prefix string) []string {
	if last == nil {
		return nil
	}
	var d struct {
		Items []struct {
			Image string `json:"image"`
		} `json:"items"`
	}
	if json.Unmarshal(last.Data, &d) != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, it := range d.Items {
		target, ok := strings.CutPrefix(it.Image, imageRef)
		if !ok || seen[target] {
			continue
		}
		if _, ok := TargetID(target, prefix); ok {
			seen[target] = true
			out = append(out, target)
		}
	}
	return out
}

// TargetID is the id of a target `<prefix>-<id>`; ok is false for any other
// text, so a browser can never name a path.
func TargetID(target, prefix string) (id string, ok bool) {
	id, ok = strings.CutPrefix(target, prefix+"-")
	if !ok || !idPattern.MatchString(id) {
		return "", false
	}
	return id, true
}

// MediaCoverURL is <base>/<api>/<segments…>, e.g. the app's mediacover path;
// the connection's sub-path (URL Base) is kept. Segments must be checked ids
// and fixed names.
func MediaCoverURL(base *url.URL, api string, segments ...string) *url.URL {
	return base.JoinPath(append(strings.Split(api, "/"), segments...)...)
}

// WithoutCovers wraps a Describe so its descriptions carry no cover: the
// `covers` option is off and the value has no image reference at all.
func WithoutCovers(d Describe) Describe {
	return func(raw json.RawMessage, base *url.URL) Description {
		out := d(raw, base)
		out.Image, out.Shape = "", ""
		return out
	}
}

// StripListCovers removes the cover of every item (the `covers` option is off).
func StripListCovers(items []ListItem) []ListItem {
	for i := range items {
		items[i].Image, items[i].Shape = "", ""
	}
	return items
}
