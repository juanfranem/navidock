package config

import (
	"encoding/json"
	"regexp"
	"strings"
)

// MaxEmbedURL is the longest address of an embedded page, in bytes.
const MaxEmbedURL = 2048

// EmbedOptions are the options of an "embed" card (M20d, ADR 0084): another
// web page in a sandboxed iframe.
type EmbedOptions struct {
	Title string `json:"title,omitempty"`
	// URL is the page; only its origin goes into the Content-Security-Policy.
	URL string `json:"url"`
	// Public lets guests see the card; by default only signed-in users do.
	Public bool `json:"public,omitempty"`
}

// embedHost is the host (and port) an embed address may have: ASCII letters,
// digits, dots and hyphens. IPv6 literals are refused: a CSP host-source
// cannot express them, so the frame would never load. Nothing in it can end a CSP
// source or start a new directive.
var embedHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(?::[0-9]{1,5})?$`)

// EmbedOrigin returns the origin ("scheme://host[:port]", lower case) of an
// embed address, and false if the address is not an acceptable one: absolute
// http(s), a plain host, no user info.
func EmbedOrigin(raw string) (string, bool) {
	if len(raw) > MaxEmbedURL || !isWebURL(raw) {
		return "", false
	}
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return "", false
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	if !embedHost.MatchString(authority) {
		return "", false
	}
	return strings.ToLower(scheme + "://" + authority), true
}

func validateEmbed(raw json.RawMessage, path string) []Problem {
	var o EmbedOptions
	if p := decodeOptions(raw, path, &o); p != nil {
		return p
	}
	v := validator{}
	v.text(path+".title", o.Title, false, MaxCardTitle)
	switch {
	case o.URL == "":
		v.add(path+".url", CodeRequired)
	case len(o.URL) > MaxEmbedURL:
		v.add(path+".url", CodeTooLong)
	default:
		if _, ok := EmbedOrigin(o.URL); !ok {
			v.add(path+".url", CodeInvalidURL)
		}
	}
	return v.problems
}

func canonicalEmbed(raw json.RawMessage) (json.RawMessage, error) {
	var o EmbedOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
	}
	return json.Marshal(o)
}

// EmbedFrame is the origin of one saved embed card and whether guests may
// see it (the CSP of a visitor lists the origins that visitor may see).
type EmbedFrame struct {
	Origin string
	Public bool
}

// embedFrames lists the embed cards of doc, one entry per distinct origin; an
// origin is public if any card with it is.
func embedFrames(doc Document) []EmbedFrame {
	var out []EmbedFrame
	index := map[string]int{}
	for _, b := range doc.Boards {
		for _, s := range b.Sections {
			for _, c := range s.Cards {
				if c.Type != "embed" {
					continue
				}
				var o EmbedOptions
				if json.Unmarshal(c.Options, &o) != nil {
					continue
				}
				origin, ok := EmbedOrigin(o.URL)
				if !ok {
					continue
				}
				if i, seen := index[origin]; seen {
					out[i].Public = out[i].Public || o.Public
					continue
				}
				index[origin] = len(out)
				out = append(out, EmbedFrame{Origin: origin, Public: o.Public})
			}
		}
	}
	return out
}
