package traefik

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxErrorRunes is how much of a router's or service's first error text a
// value keeps; the text may name hosts.
const maxErrorRunes = 200

// The structs below declare only what is shown. Router rules and middleware
// settings are in the answers but not here, so they are never decoded. The
// keys of serverStatus (server URLs) are decoded into a map but only the
// UP/DOWN values are counted; the keys are dropped.

type counter struct {
	Total    int64 `json:"total"`
	Warnings int64 `json:"warnings"`
	Errors   int64 `json:"errors"`
}

type section struct {
	Routers     *counter `json:"routers"`
	Services    *counter `json:"services"`
	Middlewares *counter `json:"middlewares"`
}

type overview struct {
	HTTP *section `json:"http"`
	TCP  *section `json:"tcp"`
	UDP  *section `json:"udp"`
}

// parseOverview decodes /api/overview; none of the three sections is
// invalid_response.
func parseOverview(body []byte) (overview, error) {
	var o overview
	if err := json.Unmarshal(body, &o); err != nil {
		return overview{}, invalid(err)
	}
	if o.HTTP == nil && o.TCP == nil && o.UDP == nil {
		return overview{}, invalid(errors.New("overview without http, tcp or udp"))
	}
	return o, nil
}

// overviewValue sums the sections: routers, services, middlewares, then the
// warnings and errors of all of them. A missing section or counter is zero.
func overviewValue(body []byte) (integration.Value, error) {
	o, err := parseOverview(body)
	if err != nil {
		return integration.Value{}, err
	}
	var routers, services, middlewares, warnings, errs int64
	add := func(total *int64, c *counter) {
		if c == nil {
			return
		}
		*total += max(c.Total, 0)
		warnings += max(c.Warnings, 0)
		errs += max(c.Errors, 0)
	}
	for _, s := range []*section{o.HTTP, o.TCP, o.UDP} {
		if s == nil {
			continue
		}
		add(&routers, s.Routers)
		add(&services, s.Services)
		add(&middlewares, s.Middlewares)
	}
	items := []integration.CountItem{
		{LabelKey: "routers", Value: routers},
		{LabelKey: "services", Value: services},
		{LabelKey: "middlewares", Value: middlewares},
		{LabelKey: "warnings", Value: warnings},
		{LabelKey: "errors", Value: errs},
	}
	return marshal(integration.CountsData{Items: items}, &integration.Stat{Value: strconv.FormatInt(routers, 10)})
}

// entry is a router or service of a list, reduced to what is shown.
type entry struct {
	name   string
	kind   string // "HTTP router", "TCP service", ...
	status string
	err    string // first error text, cut
	up     int
	down   int
}

type rawEntry struct {
	Name         string            `json:"name"`
	Status       string            `json:"status"`
	Error        []string          `json:"error"`
	ServerStatus map[string]string `json:"serverStatus"`
}

var protoNames = map[string]string{"http": "HTTP", "tcp": "TCP", "udp": "UDP"}

// parseList decodes one list answer. The keys of serverStatus (server URLs)
// are dropped: only how many values are UP or DOWN is kept.
func parseList(body []byte, l list) ([]entry, error) {
	var raw []rawEntry
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, invalid(err)
	}
	kind := protoNames[l.proto] + " " + l.kind[:len(l.kind)-1]
	out := make([]entry, 0, len(raw))
	for _, r := range raw {
		if r.Name == "" {
			continue
		}
		e := entry{name: r.Name, kind: kind, status: r.Status}
		if len(r.Error) > 0 {
			e.err = cut(scrub(r.Error[0]), maxErrorRunes)
		}
		for _, s := range r.ServerStatus {
			switch s {
			case "UP":
				e.up++
			case "DOWN":
				e.down++
			}
		}
		out = append(out, e)
	}
	return out, nil
}

var (
	urlToken = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://\S*`)
	// configWord is where Traefik starts to quote the configuration in an
	// error text: the router rule or the backend URL follows the word, after
	// a space, a colon or a quote ("parsing rule Host(...)", "invalid rule:
	// \"HostSNI(...)\"", "server URL http://...").
	configWord = regexp.MustCompile(`\b(rule|server URL)\b`)
)

// scrub removes what Traefik embeds in its error texts: everything after the
// first "rule" or "server URL" goes, so only the fixed words before stay; any
// other scheme://... token becomes "<url>".
func scrub(s string) string {
	if loc := configWord.FindStringIndex(s); loc != nil {
		s = s[:loc[1]]
	}
	return urlToken.ReplaceAllString(s, "<url>")
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// level is the severity of an entry: "" for a working one.
func (e entry) level() string {
	lvl := ""
	switch e.status {
	case "disabled":
		lvl = "error"
	case "warning":
		lvl = "warning"
	}
	switch {
	case e.down > 0 && e.up == 0:
		lvl = "error"
	case e.down > 0 && lvl == "":
		lvl = "warning"
	}
	return lvl
}

// problemsValue lists the entries that are not working, errors first, then
// warnings, then by name, cut to limit. The stat is the number of problems.
func problemsValue(entries []entry, limit int) (integration.Value, error) {
	type problem struct {
		entry
		level string
	}
	var ps []problem
	for _, e := range entries {
		if lvl := e.level(); lvl != "" {
			ps = append(ps, problem{e, lvl})
		}
	}
	rank := func(l string) int {
		if l == "error" {
			return 0
		}
		return 1
	}
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if ra, rb := rank(a.level), rank(b.level); ra != rb {
			return ra < rb
		}
		if a.name != b.name {
			return a.name < b.name
		}
		return a.kind < b.kind
	})
	stat := &integration.Stat{Value: strconv.Itoa(len(ps))}
	if len(ps) == 0 {
		stat.LabelKeys = "allWorking"
	}
	type item struct {
		Title   string `json:"title"`
		Source  string `json:"source"`
		Summary string `json:"summary,omitempty"`
		Level   string `json:"level"`
	}
	items := make([]item, 0, min(len(ps), limit))
	for _, p := range ps {
		if len(items) == limit {
			break
		}
		summary := p.err
		if p.down > 0 {
			down := fmt.Sprintf("%d/%d DOWN", p.down, p.up+p.down)
			if summary != "" {
				summary += " · "
			}
			summary += down
		}
		items = append(items, item{Title: p.name, Source: p.kind, Summary: summary, Level: p.level})
	}
	return marshal(struct {
		Items []item `json:"items"`
	}{items}, stat)
}

func marshal(data any, stat *integration.Stat) (integration.Value, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Stat: stat, Data: b}, nil
}
