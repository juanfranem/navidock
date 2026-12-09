// Package aemet is the built-in "AEMET OpenData" integration: the daily and
// hourly forecast of a Spanish municipality (M4f, M13c) and the weather
// warnings of an area (M13c). The API key is a connection
// secret the host injects as the api_key header (ADR 0023); this package
// never sees it.
package aemet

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
	defaultBase     = "https://opendata.aemet.es/opendata"
	dailyPath       = "/api/prediccion/especifica/municipio/diaria/"
	maxBodyBytes    = 1 << 20
	hourlyBodyBytes = 2 << 20
	// testMunicipality is Madrid, asked for by TestConnection.
	testMunicipality = "28079"
)

var (
	municipalityPattern = regexp.MustCompile(`^[0-9]{5}$`)
	areaPattern         = regexp.MustCompile(`^(esp|[0-9]{2})$`)
)

// AEMET implements integration.Integration, OptionsValidator and
// ConnectionTester.
type AEMET struct {
	base   *url.URL
	origin string
}

// New returns the AEMET integration for the real service.
func New() AEMET { return newWithBase(defaultBase) }

// newWithBase points the integration at another server (tests); the
// connection's fixed origin follows it, so the host injects the key there.
func newWithBase(base string) AEMET {
	u, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	origin, ok := integration.Origin(u)
	if !ok {
		panic("aemet: no origin for " + base)
	}
	return AEMET{base: u, origin: origin}
}

// Manifest implements integration.Integration.
func (a AEMET) Manifest() integration.Manifest {
	minH, maxH := minHours, maxHours
	en, es := texts()
	return integration.Manifest{
		ID: "aemet", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields:   []integration.Field{},
			Origin:   a.origin,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "api_key",
			},
		},
		Cards: []integration.CardSpec{
			{
				Type: "aemet.forecast", LabelKey: "card", View: "forecast", Stat: true,
				TTL: 30 * time.Minute, W: 2, H: 2,
				Fields: []integration.Field{connectionField(), municipalityField()},
			},
			{
				Type: "aemet.hourly", LabelKey: "hourlyCard", View: "list", Stat: true,
				TTL: 30 * time.Minute, W: 2, H: 3,
				Fields: []integration.Field{connectionField(), municipalityField(),
					{Key: "hours", Type: integration.FieldNumber, LabelKey: "hours", HelpKey: "hoursHelp",
						Min: &minH, Max: &maxH, Default: json.RawMessage(`24`)},
				},
			},
			{
				Type: "aemet.warnings", LabelKey: "warningsCard", View: "list", Stat: true,
				TTL: 15 * time.Minute, W: 2, H: 2,
				Fields: []integration.Field{connectionField(),
					{Key: "area", Type: integration.FieldSelect, LabelKey: "area", HelpKey: "areaHelp",
						Required: true, Choices: areaChoices(), Default: json.RawMessage(`"esp"`)},
				},
			},
		},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

type options struct {
	Municipality string `json:"municipality"`
	Hours        int    `json:"hours"`
	Area         string `json:"area"`
}

func connectionField() integration.Field {
	return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "account", Required: true}
}

// municipalityField is searched by name in the form (the code is stored).
func municipalityField() integration.Field {
	return integration.Field{Key: "municipality", Type: integration.FieldText, LabelKey: "municipality",
		HelpKey: "municipalityHelp", Required: true, MaxLength: 5, Search: integration.SearchAEMETMunicipality}
}

func areaChoices() []integration.Choice {
	cs := make([]integration.Choice, len(warningsAreas))
	for i, a := range warningsAreas {
		cs[i] = integration.Choice{Value: a.Code, LabelKey: "area." + a.Code}
	}
	return cs
}

// ValidateOptions implements integration.OptionsValidator: the municipality
// of the cards that have one (the area is a select, checked by the host).
func (AEMET) ValidateOptions(cardType string, raw json.RawMessage, path string) []integration.Problem {
	if cardType == "aemet.warnings" {
		return nil
	}
	var o options
	if json.Unmarshal(raw, &o) != nil || !municipalityPattern.MatchString(o.Municipality) {
		return []integration.Problem{{Path: path + ".municipality", Code: "invalid_format"}}
	}
	return nil
}

// Fetch implements integration.Integration: step 1 asks where the data is,
// step 2 reads it there.
func (a AEMET) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || card.Connection == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "aemet.warnings":
		return a.warnings(ctx, env, o)
	case "aemet.hourly":
		return a.hourly(ctx, env, o)
	}
	return a.forecast(ctx, env, o)
}

func notConfigured() error { return &integration.Error{Code: integration.CodeNotConfigured} }

func (a AEMET) forecast(ctx context.Context, env integration.Env, o options) (integration.Value, error) {
	if !municipalityPattern.MatchString(o.Municipality) {
		return integration.Value{}, notConfigured()
	}
	datos, err := a.locate(ctx, env, dailyPath, o.Municipality)
	if err != nil {
		return integration.Value{}, err
	}
	body, charset, err := data(ctx, env, datos, maxBodyBytes)
	if err != nil {
		return integration.Value{}, err
	}
	f, err := parseDaily(body, charset)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return integration.Value{}, err
	}
	first := f.Days[0]
	return integration.Value{
		Stat: &integration.Stat{
			Value: strconv.Itoa(first.Max), Unit: "°C", Label: f.Place, Condition: first.Condition,
		},
		Data: raw,
	}, nil
}

func (a AEMET) hourly(ctx context.Context, env integration.Env, o options) (integration.Value, error) {
	if !municipalityPattern.MatchString(o.Municipality) {
		return integration.Value{}, notConfigured()
	}
	hours := o.Hours
	if hours == 0 {
		hours = defaultHours
	}
	hours = min(max(hours, minHours), maxHours)
	datos, err := a.locate(ctx, env, hourlyPath, o.Municipality)
	if err != nil {
		return integration.Value{}, err
	}
	body, charset, err := data(ctx, env, datos, hourlyBodyBytes)
	if err != nil {
		return integration.Value{}, err
	}
	d, stat, err := parseHourly(body, charset, hours, env.Now(), o.Municipality)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Stat: stat, Data: raw}, nil
}

func (a AEMET) warnings(ctx context.Context, env integration.Env, o options) (integration.Value, error) {
	if !areaPattern.MatchString(o.Area) {
		return integration.Value{}, notConfigured()
	}
	datos, err := a.locate(ctx, env, warningsPath, o.Area)
	if err != nil {
		// AEMET answers 404 "no data" when nothing is in force.
		var e *integration.Error
		if errors.As(err, &e) && e.Code == integration.CodeUpstreamStatus && e.Status == http.StatusNotFound {
			return warningsValue(nil, 0)
		}
		return integration.Value{}, err
	}
	body, _, err := data(ctx, env, datos, maxArchiveBytes)
	if err != nil {
		return integration.Value{}, err
	}
	items, total, err := parseWarnings(body, env.Now())
	if err != nil {
		return integration.Value{}, err
	}
	return warningsValue(items, total)
}

// warningsValue is the value of the warnings card: the items (at most
// maxWarnings) and the number of active warnings.
func warningsValue(items []warningItem, total int) (integration.Value, error) {
	if items == nil {
		items = []warningItem{}
	}
	raw, err := json.Marshal(struct {
		Items []warningItem `json:"items"`
	}{items})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Stat: &integration.Stat{Value: strconv.Itoa(total)}, Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: step 1 for Madrid.
func (a AEMET) TestConnection(ctx context.Context, _ integration.Connection, env integration.Env) error {
	_, err := a.locate(ctx, env, dailyPath, testMunicipality)
	return err
}

// envelope is AEMET's step-1 answer.
type envelope struct {
	Estado *int   `json:"estado"`
	Datos  string `json:"datos"`
}

// response is one answer of the API, read whole.
type response struct {
	status      int
	contentType string
	body        []byte
}

// get asks for u as JSON and reads at most limit bytes of the answer.
func get(ctx context.Context, env integration.Env, u string, limit int64) (response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return response{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return response{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := integration.ReadBody(resp, limit)
	if err != nil {
		return response{}, err
	}
	return response{resp.StatusCode, resp.Header.Get("Content-Type"), body}, nil
}

// locate runs step 1 and returns the URL of the data, checked to be on the
// same scheme and host as the API (the only place the key may go).
func (a AEMET) locate(ctx context.Context, env integration.Env, path, arg string) (*url.URL, error) {
	resp, err := get(ctx, env, a.base.JoinPath(path, arg).String(), maxBodyBytes)
	if err != nil {
		return nil, err
	}
	var e envelope
	if err := json.Unmarshal(resp.body, &e); err != nil {
		if serr := integration.StatusError(resp.status); serr != nil {
			return nil, serr
		}
		return nil, invalid(err)
	}
	status := resp.status
	if e.Estado != nil {
		status = *e.Estado
	}
	if status != http.StatusOK {
		if serr := integration.StatusError(status); serr != nil {
			return nil, serr
		}
		return nil, &integration.Error{Code: integration.CodeUpstreamStatus, Status: status}
	}
	if e.Datos == "" {
		return nil, invalid(errors.New("no datos"))
	}
	datos, err := url.Parse(e.Datos)
	if err != nil || datos.Scheme != a.base.Scheme || datos.Host != a.base.Host || datos.User != nil {
		return nil, invalid(errors.New("datos is not on the API host"))
	}
	return datos, nil
}

// data runs step 2: the body and the charset its Content-Type names.
func data(ctx context.Context, env integration.Env, u *url.URL, limit int64) ([]byte, string, error) {
	resp, err := get(ctx, env, u.String(), limit)
	if err != nil {
		return nil, "", err
	}
	if serr := integration.StatusError(resp.status); serr != nil {
		return nil, "", serr
	}
	return resp.body, charsetOf(resp.contentType), nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
