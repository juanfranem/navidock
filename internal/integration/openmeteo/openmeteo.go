// Package openmeteo is the built-in "Open-Meteo" integration: the daily
// forecast of any place on Earth from the free Open-Meteo API, with no key
// and no connection (M11d). Only the coordinates go upstream, to one fixed
// origin; the place is never looked up by name. Weather data by Open-Meteo.com
// (CC BY 4.0).
package openmeteo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultBase  = "https://api.open-meteo.com"
	forecastPath = "/v1/forecast"
	dailyFields  = "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max"
	maxBodyBytes = 1 << 20

	defaultDays = 5
	maxDays     = 7
	maxName     = 60
)

// coordinatePattern is what a latitude or longitude may look like: an
// optional minus sign, whole degrees and up to six decimals, with a dot.
var coordinatePattern = regexp.MustCompile(`^-?[0-9]{1,3}(\.[0-9]{1,6})?$`)

// OpenMeteo implements integration.Integration and OptionsValidator.
type OpenMeteo struct {
	base string
}

// New returns the Open-Meteo integration for the real service.
func New() OpenMeteo { return newWithBase(defaultBase) }

// newWithBase points the integration at another server (tests only); user
// text never chooses the host.
func newWithBase(base string) OpenMeteo { return OpenMeteo{base: base} }

// Manifest implements integration.Integration.
func (OpenMeteo) Manifest() integration.Manifest {
	one, seven := 1, maxDays
	return integration.Manifest{
		ID: "openmeteo", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Cards: []integration.CardSpec{{
			Type: "openmeteo.forecast", LabelKey: "card", View: "forecast", Stat: true,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "name", Type: integration.FieldText, LabelKey: "name", HelpKey: "nameHelp", MaxLength: maxName},
				{Key: "latitude", Type: integration.FieldText, LabelKey: "latitude", HelpKey: "latitudeHelp",
					Required: true, MaxLength: 12},
				{Key: "longitude", Type: integration.FieldText, LabelKey: "longitude", HelpKey: "longitudeHelp",
					Required: true, MaxLength: 12},
				{Key: "units", Type: integration.FieldSelect, LabelKey: "units",
					Choices: []integration.Choice{
						{Value: "metric", LabelKey: "metric"},
						{Value: "imperial", LabelKey: "imperial"},
					}, Default: json.RawMessage(`"metric"`)},
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &seven,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"card":          "Open-Meteo forecast",
				"name":          "Place name",
				"nameHelp":      "Optional label shown on the card, e.g. Madrid.",
				"latitude":      "Latitude",
				"latitudeHelp":  "Degrees with a dot, from -90 to 90, e.g. 40.4168. Right-click the place on a map to copy its coordinates.",
				"longitude":     "Longitude",
				"longitudeHelp": "Degrees with a dot, from -180 to 180, e.g. -3.7038.",
				"units":         "Units",
				"metric":        "Metric (°C)",
				"imperial":      "Imperial (°F)",
				"days":          "Days",
				"attribution":   "Weather data by Open-Meteo.com (CC BY 4.0).",
			},
			"es": {
				"card":          "Previsión de Open-Meteo",
				"name":          "Nombre del lugar",
				"nameHelp":      "Etiqueta opcional que se muestra en la tarjeta, p. ej. Madrid.",
				"latitude":      "Latitud",
				"latitudeHelp":  "Grados con punto, de -90 a 90, p. ej. 40.4168. Pulsa con el botón derecho sobre el lugar en un mapa para copiar sus coordenadas.",
				"longitude":     "Longitud",
				"longitudeHelp": "Grados con punto, de -180 a 180, p. ej. -3.7038.",
				"units":         "Unidades",
				"metric":        "Métricas (°C)",
				"imperial":      "Imperiales (°F)",
				"days":          "Días",
				"attribution":   "Datos meteorológicos de Open-Meteo.com (CC BY 4.0).",
			},
		},
	}
}

type options struct {
	Name      string `json:"name"`
	Latitude  string `json:"latitude"`
	Longitude string `json:"longitude"`
	Units     string `json:"units"`
	Days      int    `json:"days"`
}

// inRange reports whether s is a well-formed coordinate within ±limit.
func inRange(s string, limit float64) (wellFormed, ok bool) {
	if !coordinatePattern.MatchString(s) {
		return false, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return false, false
	}
	return true, f >= -limit && f <= limit
}

// ValidateOptions implements integration.OptionsValidator: the coordinates
// are typed text, so their format and range are checked here.
func (OpenMeteo) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	for _, c := range []struct {
		key, value string
		limit      float64
	}{{"latitude", o.Latitude, 90}, {"longitude", o.Longitude, 180}} {
		switch formed, ok := inRange(c.value, c.limit); {
		case !formed:
			problems = append(problems, integration.Problem{Path: path + "." + c.key, Code: "invalid_format"})
		case !ok:
			problems = append(problems, integration.Problem{Path: path + "." + c.key, Code: "out_of_range"})
		}
	}
	return problems
}

// Fetch implements integration.Integration: one request for the daily
// forecast of the coordinates.
func (o OpenMeteo) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var opts options
	if err := json.Unmarshal(card.Options, &opts); err != nil || len(o.ValidateOptions("", card.Options, "")) > 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	days := opts.Days
	if days < 1 || days > maxDays {
		days = defaultDays
	}
	imperial := opts.Units == "imperial"

	q := url.Values{
		"latitude":      {opts.Latitude},
		"longitude":     {opts.Longitude},
		"daily":         {dailyFields},
		"timezone":      {"auto"},
		"forecast_days": {strconv.Itoa(days)},
	}
	unit := "°C"
	if imperial {
		q.Set("temperature_unit", "fahrenheit")
		unit = "°F"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.base+forecastPath+"?"+q.Encode(), nil)
	if err != nil {
		return integration.Value{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return integration.Value{}, err
	}
	if resp.StatusCode == http.StatusBadRequest {
		// Open-Meteo says what it did not like in "reason"; that text is not
		// passed on, the options are what to fix.
		_ = resp.Body.Close()
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidOptions}
	}
	if err := integration.StatusError(resp.StatusCode); err != nil {
		_ = resp.Body.Close()
		return integration.Value{}, err
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return integration.Value{}, err
	}
	f, err := parseDaily(body, days)
	if err != nil {
		return integration.Value{}, err
	}
	f.Place = opts.Name
	raw, err := json.Marshal(f)
	if err != nil {
		return integration.Value{}, err
	}
	first := f.Days[0]
	return integration.Value{
		Stat: &integration.Stat{Value: strconv.Itoa(first.Max), Unit: unit, Label: opts.Name, Condition: first.Condition},
		Data: raw,
	}, nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

var errNoDays = errors.New("no day with temperatures")
