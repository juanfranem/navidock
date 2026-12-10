package peanut

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// maxBodyBytes caps every answer: a UPS is a few dozen variables.
const maxBodyBytes = 256 << 10

// upsPattern is what the "ups" option may hold; it is a NUT device name and
// goes into the request path.
var upsPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Alarm levels of the meters (percent).
const (
	batteryError, batteryWarning = 20, 50
	loadWarning, loadError       = 80, 95
)

// maxRuntime and maxPower bound what is believed: seconds and watts.
const maxRuntime, maxPower = 1e9, 1e9

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// target reads the connection's address (sub-path kept) and, for a card, the
// "ups" option. A bad address is not_configured, a bad name invalid_options;
// neither sends anything.
func target(conn *integration.Connection, options json.RawMessage) (*url.URL, string, error) {
	base, err := downloads.BaseURL(conn)
	if err != nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var o struct {
		UPS string `json:"ups"`
	}
	if len(options) > 0 {
		if err := json.Unmarshal(options, &o); err != nil {
			return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
		}
	}
	if o.UPS != "" && !upsPattern.MatchString(o.UPS) {
		return nil, "", &integration.Error{Code: integration.CodeInvalidOptions, Err: errors.New("the UPS name has characters that are not allowed")}
	}
	return base, o.UPS, nil
}

// get returns the body of a 2xx answer and the status of any other answer as
// found; 404 is told apart so the caller can treat it as "no such UPS".
func get(ctx context.Context, env integration.Env, base *url.URL, path string, query url.Values) (body []byte, notFound bool, err error) {
	u := base.JoinPath("api", "v1", path)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, false, err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, false, err
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, true, nil
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, false, serr
	}
	body, err = integration.ReadBody(resp, maxBodyBytes)
	return body, false, err
}

// device is the flat object of NUT variables PeaNUT answers.
type device map[string]json.RawMessage

func parseDevice(raw json.RawMessage) (device, error) {
	var d device
	if err := json.Unmarshal(raw, &d); err != nil || d == nil {
		return nil, invalid(errors.Join(err, errors.New("a device is not a JSON object")))
	}
	return d, nil
}

// Fetch implements integration.Integration: the named UPS, or the first one.
func (PeaNUT) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "peanut.ups" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type")}
	}
	base, ups, err := target(card.Connection, card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	var dev device
	if ups == "" {
		list, err := readList(ctx, env, base)
		if err != nil {
			return integration.Value{}, err
		}
		if len(list) > 0 {
			dev = list[0]
		}
	} else {
		body, notFound, err := get(ctx, env, base, "devices/"+url.PathEscape(ups), nil)
		if err != nil {
			return integration.Value{}, err
		}
		// PeaNUT answers 404 for any internal error too: "Nothing to show yet".
		if !notFound {
			if dev, err = parseDevice(body); err != nil {
				return integration.Value{}, err
			}
		}
	}
	return value(dev)
}

// readList is GET /api/v1/devices?meta=true: an array of devices.
func readList(ctx context.Context, env integration.Env, base *url.URL) ([]device, error) {
	body, notFound, err := get(ctx, env, base, "devices", url.Values{"meta": {"true"}})
	if err != nil {
		return nil, err
	}
	if notFound {
		return nil, integration.StatusError(http.StatusNotFound)
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(body, &raws); err != nil || raws == nil {
		return nil, invalid(errors.Join(err, errors.New("the device list is not an array")))
	}
	list := make([]device, 0, len(raws))
	for _, raw := range raws {
		d, err := parseDevice(raw)
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, nil
}

// TestConnection implements integration.ConnectionTester: one list request
// that passes only for a JSON array.
func (PeaNUT) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, _, err := target(&conn, nil)
	if err != nil {
		return err
	}
	_, err = readList(ctx, env, base)
	return err
}

// number reads a NUT variable sent as a JSON number or as a string.
func (d device) number(key string) (float64, bool) {
	raw, ok := d[key]
	if !ok {
		return 0, false
	}
	s := strings.TrimSpace(string(raw))
	if uq, err := strconv.Unquote(s); err == nil {
		s = strings.TrimSpace(uq)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func (d device) text(key string) string {
	var s string
	if err := json.Unmarshal(d[key], &s); err != nil {
		return ""
	}
	return s
}

// flagKeys are the manifest text keys of the ups.status flags NaviDock knows;
// others are dropped.
var flagKeys = map[string]string{
	"OL": "statusOL", "OB": "statusOB", "LB": "statusLB", "CHRG": "statusCHRG", "DISCHRG": "statusDISCHRG",
	"RB": "statusRB", "OVER": "statusOVER", "BYPASS": "statusBYPASS", "OFF": "statusOFF", "FSD": "statusFSD",
}

// statusKeys turns "OL CHRG" into the text keys of "Online" and "Charging", in
// the order given; the UI translates them.
// The keys come space-separated, as Stat.LabelKeys has them.
func statusKeys(status string) string {
	var keys []string
	for _, f := range strings.Fields(status) {
		if k, ok := flagKeys[f]; ok && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return strings.Join(keys, " ")
}

func hasFlag(status, flag string) bool {
	return slices.Contains(strings.Fields(status), flag)
}

// percent is v when it is a percentage, rounded to a whole.
func percent(v float64, ok bool) (int64, bool) {
	if !ok || v < 0 || v > 100 {
		return 0, false
	}
	return int64(math.Round(v)), true
}

// batteryLevel: error when low, to be replaced or nearly empty, warning when
// running on battery or at half charge.
func batteryLevel(pct int64, status string) string {
	switch {
	case pct <= batteryError || hasFlag(status, "LB") || hasFlag(status, "RB"):
		return "error"
	case pct <= batteryWarning || hasFlag(status, "OB"):
		return "warning"
	}
	return ""
}

func loadLevel(pct int64) string {
	switch {
	case pct >= loadError:
		return "error"
	case pct >= loadWarning:
		return "warning"
	}
	return ""
}

// value builds the gauge card from one device (nil: no UPS, nothing to show).
func value(d device) (integration.Value, error) {
	g := integration.GaugeData{Items: []integration.GaugeItem{}}
	var stat *integration.Stat
	if d != nil {
		status := d.text("ups.status")
		if pct, ok := percent(d.number("battery.charge")); ok {
			g.Items = append(g.Items, integration.GaugeItem{LabelKey: "battery", Percent: pct, Level: batteryLevel(pct, status)})
		}
		if pct, ok := percent(d.number("ups.load")); ok {
			item := integration.GaugeItem{LabelKey: "upsLoad", Percent: pct, Level: loadLevel(pct)}
			if w, ok := d.number("ups.realpower"); ok && w >= 0 && w <= maxPower {
				watts := math.Round(w)
				item.Value, item.Unit = &watts, "W"
			}
			g.Items = append(g.Items, item)
		}
		keys := statusKeys(status)
		if secs, ok := d.number("battery.runtime"); ok && secs >= 0 && secs <= maxRuntime {
			stat = &integration.Stat{Value: strconv.FormatInt(int64(math.Round(secs/60)), 10), Unit: "min", LabelKeys: keys}
		} else if keys != "" {
			// No runtime: the stat is the status alone.
			stat = &integration.Stat{Value: "–", LabelKeys: keys}
		}
	}
	out, err := json.Marshal(g)
	return integration.Value{Data: out, Stat: stat}, err
}
