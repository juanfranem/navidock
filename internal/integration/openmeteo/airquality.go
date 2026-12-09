package openmeteo

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	airDefaultBase = "https://air-quality-api.open-meteo.com"
	airPath        = "/v1/air-quality"
	airCurrent     = "european_aqi,pm10,pm2_5,uv_index"
	airCardType    = "openmeteo.air-quality"
)

// band is a range of an index: the translated text key, the highest value it
// holds (inclusive, on the value as displayed) and the level the list draws
// ("" for the harmless ones).
type band struct {
	key   string
	max   float64
	level string
}

// aqiBands are the European Air Quality Index bands of the Open-Meteo docs,
// applied to the index rounded to a whole number.
var aqiBands = []band{
	{"aqiGood", 20, ""}, {"aqiFair", 40, ""}, {"aqiModerate", 60, "info"},
	{"aqiPoor", 80, "warning"}, {"aqiVeryPoor", 100, "error"}, {"aqiExtremelyPoor", math.Inf(1), "error"},
}

// uvBands are the WHO UV index bands, applied to the index rounded to one
// decimal as displayed: low below 3, moderate below 6, high below 8, very high
// below 11, extreme from 11.
var uvBands = []band{
	{"uvLow", 2.9, ""}, {"uvModerate", 5.9, "info"}, {"uvHigh", 7.9, "warning"},
	{"uvVeryHigh", 10.9, "error"}, {"uvExtreme", math.Inf(1), "error"},
}

// bandOf returns the band holding v, the last one for anything above.
func bandOf(bands []band, v float64) band {
	for _, b := range bands {
		if v <= b.max {
			return b
		}
	}
	return bands[len(bands)-1]
}

// airAnswer holds the fields of Open-Meteo's `current` block the card uses;
// each may be absent or null.
type airAnswer struct {
	Current *struct {
		AQI  *float64 `json:"european_aqi"`
		PM10 *float64 `json:"pm10"`
		PM25 *float64 `json:"pm2_5"`
		UV   *float64 `json:"uv_index"`
	} `json:"current"`
}

// finite returns the value of v if it is a plausible non-negative reading.
func finite(v *float64) (float64, bool) {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > 100000 {
		return 0, false
	}
	return *v, true
}

func oneDecimal(v float64) float64 { return math.Round(v*10) / 10 }

func formatNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

type airItem struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Level    string `json:"level,omitempty"`
}

var errNoAir = errors.New("no air quality reading")

// parseAir maps the `current` block to the rows of a `list` and the AQI for
// the stat (nil without one).
func parseAir(body []byte) ([]airItem, *float64, error) {
	var a airAnswer
	if err := json.Unmarshal(body, &a); err != nil {
		return nil, nil, invalid(err)
	}
	if a.Current == nil {
		return nil, nil, invalid(errors.New("no current block"))
	}
	var items []airItem
	var aqi *float64
	if v, ok := finite(a.Current.AQI); ok {
		n := math.Round(v)
		aqi = &n
		b := bandOf(aqiBands, n)
		items = append(items, airItem{Title: "Air quality", TitleKey: b.key, Summary: "AQI " + formatNumber(n), Level: b.level})
	}
	for _, p := range []struct {
		name string
		v    *float64
	}{{"PM2.5", a.Current.PM25}, {"PM10", a.Current.PM10}} {
		if v, ok := finite(p.v); ok {
			items = append(items, airItem{Title: p.name, Summary: formatNumber(oneDecimal(v)) + " µg/m³"})
		}
	}
	if v, ok := finite(a.Current.UV); ok {
		v = oneDecimal(v)
		b := bandOf(uvBands, v)
		items = append(items, airItem{Title: "UV index", TitleKey: b.key, Summary: formatNumber(v), Level: b.level})
	}
	if len(items) == 0 {
		return nil, nil, invalid(errNoAir)
	}
	return items, aqi, nil
}

// fetchAir is the Fetch of the air-quality card: one request for the current
// air quality and UV index of the coordinates.
func (o OpenMeteo) fetchAir(ctx context.Context, opts options, env integration.Env) (integration.Value, error) {
	q := url.Values{
		"latitude":  {opts.Latitude},
		"longitude": {opts.Longitude},
		"current":   {airCurrent},
		"timezone":  {"auto"},
	}
	body, err := o.get(ctx, env, o.airBase+airPath+"?"+q.Encode())
	if err != nil {
		return integration.Value{}, err
	}
	items, aqi, err := parseAir(body)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(struct {
		Items []airItem `json:"items"`
	}{items})
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: raw}
	if aqi != nil {
		v.Stat = &integration.Stat{Value: formatNumber(*aqi), Label: opts.Name}
	}
	return v, nil
}
