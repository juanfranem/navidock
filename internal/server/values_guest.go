package server

import (
	"bytes"
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// guestValue returns a copy of v for a caller without write access (ADR 0050,
// #87 = A). In the view data:
//
//   - a `url` is removed when its host is the connection's host, a LAN host
//     (private, loopback or link-local IP; single-label, .local, .lan,
//     .internal or .home.arpa name), or a host that cannot be normalised;
//
//   - in display text, the connection's host as a whole token (with an
//     optional port) becomes name, the connection's name, and private,
//     loopback and link-local IPv4 addresses become "…".
//
// Card image references are removed by dropCardImages, which runs first and
// once for every card.
//
// The stat label and value get the same text rewrite. v is not modified; on
// a decode error nothing of the data is sent.
func guestValue(v *integration.Value, origin, name string) *integration.Value {
	host := hostOf(origin)
	if v == nil || host == "" {
		return v
	}
	g := guestRedactor{host: host, name: name, hostRE: regexp.MustCompile(`(?i)\[?` + regexp.QuoteMeta(host) + `\]?(?::\d{1,5})?`)}
	out := &integration.Value{}
	if v.Stat != nil {
		s := *v.Stat
		s.Label, s.Value = g.text(s.Label), g.text(s.Value)
		out.Stat = &s
	}
	dec := json.NewDecoder(bytes.NewReader(v.Data))
	dec.UseNumber()
	var data any
	if dec.Decode(&data) != nil {
		out.Data = json.RawMessage(`{}`)
		return out
	}
	b, err := json.Marshal(g.walk(data))
	if err != nil {
		b = []byte(`{}`)
	}
	out.Data = b
	return out
}

// dropCardImages returns a copy of v without any `image` that is a card image
// reference (card-image:…), at any depth (ADR 0064 Decision 7): the image
// route is for signed-in users, so a guest's page never asks for one. YouTube
// thumbnails are not served by NaviDock and stay. It applies to every card,
// whether or not it has a connection. v is not modified; on a decode error
// nothing of the data is sent.
func dropCardImages(v *integration.Value) *integration.Value {
	if v == nil {
		return nil
	}
	out := *v
	dec := json.NewDecoder(bytes.NewReader(v.Data))
	dec.UseNumber()
	var data any
	if dec.Decode(&data) != nil {
		out.Data = json.RawMessage(`{}`)
		return &out
	}
	var walk func(any)
	walk = func(n any) {
		switch t := n.(type) {
		case map[string]any:
			for k, e := range t {
				if s, ok := e.(string); ok {
					if k == "image" && integration.CardImagePattern.MatchString(s) {
						delete(t, k)
					}
					continue
				}
				walk(e)
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(data)
	b, err := json.Marshal(data)
	if err != nil {
		b = []byte(`{}`)
	}
	out.Data = b
	return &out
}

// guestTextKeys are the display-text keys of the views (ADR 0017, 0024,
// 0042, 0047). Other string fields (ids, titleKey, labelKey, image, state)
// are never rewritten: actions and translations depend on them.
var guestTextKeys = map[string]bool{
	"name": true, "title": true, "label": true, "subtitle": true,
	"summary": true, "source": true, "alt": true, "place": true,
	// state: free text in `entities` (a "Local IP" sensor); a fixed
	// vocabulary elsewhere that never matches a host or an address.
	"state": true,
}

type guestRedactor struct {
	host, name string
	hostRE     *regexp.Regexp
}

// walk rewrites decoded view data in place; see guestValue.
func (g guestRedactor) walk(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			s, isText := e.(string)
			switch {
			case isText && k == "url":
				if h := hostOf(s); h == "" || h == g.host || lanHost(h) {
					delete(t, k)
				}
			case isText && guestTextKeys[k]:
				t[k] = g.text(s)
			case !isText:
				t[k] = g.walk(e)
			}
		}
	case []any:
		for i, e := range t {
			t[i] = g.walk(e)
		}
	}
	return v
}

// text replaces the connection's host, as a whole token, with the
// connection's name, and masks LAN IPv4 addresses.
func (g guestRedactor) text(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range g.hostRE.FindAllStringIndex(s, -1) {
		if !tokenStart(s, m[0]) || !tokenEnd(s, m[1]) {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.WriteString(g.name)
		last = m[1]
	}
	b.WriteString(s[last:])
	return ipv4Text.ReplaceAllStringFunc(b.String(), func(m string) string {
		addr, _, _ := strings.Cut(m, ":")
		if ip := net.ParseIP(addr); ip != nil && lanIP(ip) {
			return "…"
		}
		return m
	})
}

// ipv4Text finds IPv4 addresses, with an optional port, in text.
var ipv4Text = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5})?\b`)

func hostChar(c byte) bool {
	return c == '.' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// tokenStart: the match at i is not inside a longer name ("mynas.lan").
func tokenStart(s string, i int) bool { return i == 0 || !hostChar(s[i-1]) }

// tokenEnd: the match ending at i is not followed by more of a name
// ("nas.lan.example"); a sentence's full stop is fine.
func tokenEnd(s string, i int) bool {
	if i < len(s) && s[i] == '.' {
		i++
	}
	return i >= len(s) || !hostChar(s[i])
}

// lanHost reports a host only reachable on the local network.
func lanHost(h string) bool {
	if ip := net.ParseIP(h); ip != nil {
		return lanIP(ip)
	}
	// Browsers read a host whose last label is numeric or hex as an IPv4
	// address ("192.168.1", "0xC0.0xA8.1.1", octal "010"); Go does not.
	last := h[strings.LastIndex(h, ".")+1:]
	if last != "" && (strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x")) {
		return true
	}
	if !strings.Contains(h, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".lan", ".internal", ".home.arpa"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}

// cgnat is 100.64.0.0/10, used by Tailscale and common in homelabs.
var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

func lanIP(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || cgnat.Contains(ip)
}

// hostOf returns the host of a URL as integration.Origin normalises it, or
// "" when it has none.
func hostOf(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	o, ok := integration.Origin(u)
	if !ok {
		return ""
	}
	ou, err := url.Parse(o)
	if err != nil {
		return ""
	}
	return ou.Hostname()
}
