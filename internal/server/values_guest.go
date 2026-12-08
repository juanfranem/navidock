package server

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// guestValue returns a copy of v for a caller without write access (ADR 0050,
// #87 = A): every `url` whose host is the host of origin (the card's
// connection) is removed, and text that is exactly that host becomes name,
// the connection's name. v is not modified; on a decode error nothing of the
// data is sent.
func guestValue(v *integration.Value, origin, name string) *integration.Value {
	host := hostOf(origin)
	if v == nil || host == "" {
		return v
	}
	out := &integration.Value{}
	if v.Stat != nil {
		s := *v.Stat
		if isHostText(s.Label, host) {
			s.Label = name
		}
		if isHostText(s.Value, host) {
			s.Value = name
		}
		out.Stat = &s
	}
	dec := json.NewDecoder(bytes.NewReader(v.Data))
	dec.UseNumber()
	var data any
	if dec.Decode(&data) != nil {
		out.Data = json.RawMessage(`{}`)
		return out
	}
	b, err := json.Marshal(redactGuest(data, host, name))
	if err != nil {
		b = []byte(`{}`)
	}
	out.Data = b
	return out
}

// guestTextKeys are the display-text keys of the views (ADR 0017, 0024,
// 0042, 0047). Other string fields (ids, titleKey, labelKey, image, state)
// are never rewritten: actions and translations depend on them.
var guestTextKeys = map[string]bool{
	"name": true, "title": true, "label": true, "subtitle": true,
	"summary": true, "source": true, "alt": true, "place": true,
}

// redactGuest walks decoded view data; see guestValue.
func redactGuest(v any, host, name string) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if s, ok := e.(string); ok && k == "url" && hostOf(s) == host {
				delete(t, k)
				continue
			}
			if !guestTextKeys[k] {
				if _, isText := e.(string); isText {
					continue // ids, keys and image refs are not display text
				}
			}
			t[k] = redactGuest(e, host, name)
		}
	case []any:
		for i, e := range t {
			t[i] = redactGuest(e, host, name)
		}
	case string:
		if isHostText(t, host) {
			return name
		}
	}
	return v
}

// isHostText reports whether s, as a whole, names host.
func isHostText(s, host string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "/@ ") {
		return false
	}
	if strings.Contains(s, ":") && !strings.HasPrefix(s, "[") && strings.Count(s, ":") > 1 {
		s = "[" + s + "]" // a bare IPv6 address
	}
	return hostOf("http://"+s) == host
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
