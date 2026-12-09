package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	historyType = "homeassistant.history"
	// maxHistoryEntities is how many sensors a history card draws (the chart
	// view keeps four series, ADR 0059).
	maxHistoryEntities = 4
	// maxHistoryBody caps the answer: a chatty sensor over 48 hours can be large.
	maxHistoryBody = 4 << 20
	defaultHours   = 24
	maxHours       = 48
	// historyTime is the timestamp form of Home Assistant's REST API docs.
	historyTime = "2006-01-02T15:04:05+00:00"
	maxLabel    = 100
	maxUnit     = 16
)

// historySpec is the "Home Assistant history" card type (M13a2, ADR 0059): a
// small line per numeric sensor from Home Assistant's own history. Public like
// the entities card (it shows what a guest could watch as current states).
func historySpec() integration.CardSpec {
	one, most := 1, maxHours
	return integration.CardSpec{
		Type: historyType, LabelKey: "historyCard", View: "chart", Stat: true,
		TTL: 5 * time.Minute, W: 2, H: 2,
		Fields: []integration.Field{
			{Key: "connection", Type: integration.FieldConnection, LabelKey: "instance", Required: true},
			{Key: "entities", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxHistoryEntities,
				MaxLength: 255, LabelKey: "historyEntities", HelpKey: "historyEntitiesHelp", Required: true},
			{Key: "hours", Type: integration.FieldNumber, LabelKey: "hours", HelpKey: "hoursHelp",
				Min: &one, Max: &most, Default: json.RawMessage(strconv.Itoa(defaultHours))},
		},
	}
}

type historyOptions struct {
	Entities []string `json:"entities"`
	Hours    *int     `json:"hours"`
}

// validateHistory checks the saved entities of a history card: one to four
// entity ids.
func validateHistory(raw json.RawMessage, path string) []integration.Problem {
	var o historyOptions
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	if len(o.Entities) == 0 || len(o.Entities) > maxHistoryEntities {
		problems = append(problems, integration.Problem{Path: path + ".entities", Code: "invalid_format"})
	}
	for i, id := range o.Entities {
		if !entityID.MatchString(id) {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.entities[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

// fetchHistory asks Home Assistant for the states of the card's entities in
// the last `hours` hours, one request, and draws one series per entity.
func fetchHistory(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o historyOptions
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	hours := defaultHours
	if o.Hours != nil {
		hours = *o.Hours
	}
	bad := err != nil || berr != nil || len(o.Entities) == 0 || len(o.Entities) > maxHistoryEntities || hours < 1 || hours > maxHours
	for _, id := range o.Entities {
		bad = bad || !entityID.MatchString(id)
	}
	if bad {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr, errors.New("history card"))}
	}
	now := env.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Duration(hours) * time.Hour)

	// The sub-path of the connection is kept; net/url escapes path and query.
	u := base.JoinPath("api", "history", "period", start.Format(historyTime))
	u.RawQuery = "filter_entity_id=" + url.QueryEscape(strings.Join(o.Entities, ",")) +
		"&end_time=" + url.QueryEscape(now.Format(historyTime)) + "&minimal_response"
	status, body, err := getLimit(ctx, env, u.String(), maxHistoryBody)
	if err != nil {
		return integration.Value{}, err
	}
	if serr := integration.StatusError(status); serr != nil {
		return integration.Value{}, serr
	}
	series, err := parseHistory(body, o.Entities, start, now)
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(integration.ChartData{Series: series})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: historyStat(series)}, nil
}

// historyState is one state of an entity's history; the first and the last of
// a minimal_response list are full state objects, the ones between carry only
// state and last_changed.
type historyState struct {
	EntityID    string                     `json:"entity_id"`
	State       string                     `json:"state"`
	LastChanged string                     `json:"last_changed"`
	Attributes  map[string]json.RawMessage `json:"attributes"`
}

// parseHistory maps the answer, a list with one list of states per entity,
// onto one series per configured entity in card order. Each list belongs to
// the entity_id of its first state; the order of the answer does not matter.
func parseHistory(body []byte, ids []string, start, now time.Time) ([]integration.ChartSeries, error) {
	var lists [][]historyState
	if err := json.Unmarshal(body, &lists); err != nil || lists == nil {
		return nil, invalid(errors.Join(err, errors.New("not a list of state lists")))
	}
	byID := make(map[string][]historyState, len(lists))
	for _, l := range lists {
		if len(l) == 0 || l[0].EntityID == "" {
			continue
		}
		if _, dup := byID[l[0].EntityID]; !dup {
			byID[l[0].EntityID] = l
		}
	}
	series := make([]integration.ChartSeries, len(ids))
	for i, id := range ids {
		series[i] = historySeries(id, byID[id], start, now)
	}
	return series, nil
}

// historySeries draws one entity: the window is cut into 150 equal buckets
// and each keeps its last state, so a long answer becomes at most 150 points;
// one more point at now repeats the last number so the line reaches now.
func historySeries(id string, states []historyState, start, now time.Time) integration.ChartSeries {
	s := integration.ChartSeries{Label: id, Points: []integration.ChartPoint{}}
	if len(states) == 0 {
		return s
	}
	if name := attrText(states[0].Attributes["friendly_name"], maxLabel); name != "" {
		s.Label = name
	}
	s.Unit = attrText(states[0].Attributes["unit_of_measurement"], maxUnit)

	const buckets = integration.MaxChartPoints
	width := now.Sub(start) / buckets
	last := map[int]integration.ChartPoint{}
	var order []int // bucket indexes in time order
	for _, st := range states {
		t, err := time.Parse(time.RFC3339Nano, st.LastChanged)
		if err != nil {
			continue
		}
		t = t.UTC().Truncate(time.Second)
		if t.Before(start) {
			// Home Assistant's state at the start of the window: shown from the start.
			t = start
		}
		b := min(max(int(t.Sub(start)/width), 0), buckets-1)
		p := integration.ChartPoint{T: t.Format(time.RFC3339), V: historyNumber(st.State)}
		if _, seen := last[b]; !seen {
			order = append(order, b)
		}
		last[b] = p
	}
	for _, b := range order {
		s.Points = append(s.Points, last[b])
	}
	// A hole at either end is not drawn (the chart view trims it); the line
	// reaches now only when the sensor still has its last number.
	reachesNow := len(s.Points) > 0 && s.Points[len(s.Points)-1].V != nil
	for len(s.Points) > 0 && s.Points[0].V == nil {
		s.Points = s.Points[1:]
	}
	for len(s.Points) > 0 && s.Points[len(s.Points)-1].V == nil {
		s.Points = s.Points[:len(s.Points)-1]
	}
	if n := len(s.Points); n > 0 && reachesNow {
		if end, _ := time.Parse(time.RFC3339, s.Points[n-1].T); end.Before(now) {
			s.Points = append(s.Points, integration.ChartPoint{T: now.Format(time.RFC3339), V: s.Points[n-1].V})
		}
	}
	if len(s.Points) > integration.MaxChartPoints {
		s.Points = s.Points[len(s.Points)-integration.MaxChartPoints:]
	}
	return s
}

// historyNumber is a state that is a finite number the chart keeps; any
// other text (unavailable, unknown, on…) is a hole.
func historyNumber(state string) *float64 {
	s := strings.TrimSpace(state)
	if !number.MatchString(s) {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.Abs(f) > 1e15 {
		return nil
	}
	return &f
}

// attrText is a string attribute, trimmed and cut to limit characters.
func attrText(raw json.RawMessage, limit int) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	r := []rune(strings.TrimSpace(s))
	if len(r) > limit {
		r = r[:limit]
	}
	return strings.TrimSpace(string(r))
}

// historyStat is the last number of the first series that has one.
func historyStat(series []integration.ChartSeries) *integration.Stat {
	for _, s := range series {
		for i := len(s.Points) - 1; i >= 0; i-- {
			if s.Points[i].V == nil {
				continue
			}
			f := *s.Points[i].V
			v := strconv.FormatFloat(f, 'f', -1, 64)
			if len(v) > maxStatValue {
				v = strconv.FormatFloat(f, 'g', -1, 64)
			}
			if len(v) > maxStatValue {
				break
			}
			return &integration.Stat{Value: v, Unit: s.Unit, Label: s.Label}
		}
	}
	return nil
}
