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
	"slices"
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
	base    string // forecast API
	airBase string // air-quality API
}

// New returns the Open-Meteo integration for the real service.
func New() OpenMeteo { return OpenMeteo{base: defaultBase, airBase: airDefaultBase} }

// newWithBase points the integration at another server (tests only); user
// text never chooses the host.
func newWithBase(base string) OpenMeteo { return OpenMeteo{base: base, airBase: base} }

// Manifest implements integration.Integration.
func (OpenMeteo) Manifest() integration.Manifest {
	one, seven := 1, maxDays
	place := []integration.Field{
		{Key: "name", Type: integration.FieldText, LabelKey: "name", HelpKey: "nameHelp", MaxLength: maxName},
		{Key: "latitude", Type: integration.FieldText, LabelKey: "latitude", HelpKey: "latitudeHelp",
			Required: true, MaxLength: 12},
		{Key: "longitude", Type: integration.FieldText, LabelKey: "longitude", HelpKey: "longitudeHelp",
			Required: true, MaxLength: 12},
	}
	return integration.Manifest{
		ID: "openmeteo", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Cards: []integration.CardSpec{{
			Type: "openmeteo.forecast", LabelKey: "card", View: "forecast", Stat: true,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: append(slices.Clone(place),
				integration.Field{Key: "units", Type: integration.FieldSelect, LabelKey: "units",
					Choices: []integration.Choice{
						{Value: "metric", LabelKey: "metric"},
						{Value: "imperial", LabelKey: "imperial"},
					}, Default: json.RawMessage(`"metric"`)},
				integration.Field{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &seven,
					Default: json.RawMessage(strconv.Itoa(defaultDays))}),
		}, {
			Type: airCardType, LabelKey: "cardAir", View: "list", Stat: true,
			TTL: 30 * time.Minute, W: 2, H: 2, Fields: place,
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
				"cardAir":       "Open-Meteo air quality & UV",

				"aqiGood":          "Air quality: good",
				"aqiFair":          "Air quality: fair",
				"aqiModerate":      "Air quality: moderate",
				"aqiPoor":          "Air quality: poor",
				"aqiVeryPoor":      "Air quality: very poor",
				"aqiExtremelyPoor": "Air quality: extremely poor",
				"uvLow":            "UV index: low",
				"uvModerate":       "UV index: moderate",
				"uvHigh":           "UV index: high",
				"uvVeryHigh":       "UV index: very high",
				"uvExtreme":        "UV index: extreme",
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
				"cardAir":       "Calidad del aire y UV de Open-Meteo",

				"aqiGood":          "Calidad del aire: buena",
				"aqiFair":          "Calidad del aire: aceptable",
				"aqiModerate":      "Calidad del aire: moderada",
				"aqiPoor":          "Calidad del aire: mala",
				"aqiVeryPoor":      "Calidad del aire: muy mala",
				"aqiExtremelyPoor": "Calidad del aire: extremadamente mala",
				"uvLow":            "Índice UV: bajo",
				"uvModerate":       "Índice UV: moderado",
				"uvHigh":           "Índice UV: alto",
				"uvVeryHigh":       "Índice UV: muy alto",
				"uvExtreme":        "Índice UV: extremo",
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

// Fetch implements integration.Integration: one request per card: the daily
// forecast or the current air quality of the coordinates.
func (o OpenMeteo) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var opts options
	if err := json.Unmarshal(card.Options, &opts); err != nil || len(o.ValidateOptions("", card.Options, "")) > 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if card.Type == airCardType {
		return o.fetchAir(ctx, opts, env)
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
	body, err := o.get(ctx, env, o.base+forecastPath+"?"+q.Encode())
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

// get makes one GET to an Open-Meteo URL and returns the capped body.
func (OpenMeteo) get(ctx context.Context, env integration.Env, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusBadRequest {
		// Open-Meteo says what it did not like in "reason"; that text is not
		// passed on, the options are what to fix.
		_ = resp.Body.Close()
		return nil, &integration.Error{Code: integration.CodeInvalidOptions}
	}
	if err := integration.StatusError(resp.StatusCode); err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

var errNoDays = errors.New("no day with temperatures")
