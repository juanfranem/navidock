// Package aemet is the built-in "AEMET OpenData" integration: the daily
// forecast of a Spanish municipality (M4f). The API key is a connection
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
	defaultBase  = "https://opendata.aemet.es/opendata"
	dailyPath    = "/api/prediccion/especifica/municipio/diaria/"
	maxBodyBytes = 1 << 20
	// testMunicipality is Madrid, asked for by TestConnection.
	testMunicipality = "28079"
)

var municipalityPattern = regexp.MustCompile(`^[0-9]{5}$`)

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
	return integration.Manifest{
		ID: "aemet", Version: "1.0.0", Contract: integration.ContractVersion,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields:   []integration.Field{},
			Origin:   a.origin,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "api_key",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "aemet.forecast", LabelKey: "card", View: "forecast", Stat: true,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "account", Required: true},
				{Key: "municipality", Type: integration.FieldText, LabelKey: "municipality",
					HelpKey: "municipalityHelp", Required: true, MaxLength: 5},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":       "AEMET OpenData account",
				"key":              "API key",
				"keyHelp":          "Request a free key at https://opendata.aemet.es/centrodedescargas/altaUsuario. Keys expire after 3 months.",
				"card":             "AEMET forecast",
				"account":          "AEMET account",
				"municipality":     "Municipality code",
				"municipalityHelp": "The 5-digit INE municipality code: the number after \"-id\" in the address of the town's page on aemet.es, e.g. 28079 for Madrid (…/municipios/madrid-id28079).",
			},
			"es": {
				"connection":       "Cuenta de AEMET OpenData",
				"key":              "Clave de la API",
				"keyHelp":          "Pide una clave gratuita en https://opendata.aemet.es/centrodedescargas/altaUsuario. Las claves caducan a los 3 meses.",
				"card":             "Previsión de AEMET",
				"account":          "Cuenta de AEMET",
				"municipality":     "Código de municipio",
				"municipalityHelp": "El código INE del municipio, de 5 cifras: el número tras \"-id\" en la dirección de la página del municipio en aemet.es; p. ej. 28079 para Madrid (…/municipios/madrid-id28079).",
			},
		},
	}
}

type options struct {
	Municipality string `json:"municipality"`
}

// ValidateOptions implements integration.OptionsValidator.
func (AEMET) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil || !municipalityPattern.MatchString(o.Municipality) {
		return []integration.Problem{{Path: path + ".municipality", Code: "invalid_format"}}
	}
	return nil
}

// Fetch implements integration.Integration: step 1 asks where the forecast
// is, step 2 reads it there.
func (a AEMET) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || card.Connection == nil ||
		!municipalityPattern.MatchString(o.Municipality) {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	datos, err := a.locate(ctx, env, o.Municipality)
	if err != nil {
		return integration.Value{}, err
	}
	body, charset, err := data(ctx, env, datos)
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

// TestConnection implements integration.ConnectionTester: step 1 for Madrid.
func (a AEMET) TestConnection(ctx context.Context, _ integration.Connection, env integration.Env) error {
	_, err := a.locate(ctx, env, testMunicipality)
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

// get asks for u as JSON and reads at most maxBodyBytes of the answer.
func get(ctx context.Context, env integration.Env, u string) (response, error) {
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
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return response{}, err
	}
	return response{resp.StatusCode, resp.Header.Get("Content-Type"), body}, nil
}

// locate runs step 1 and returns the URL of the data, checked to be on the
// same scheme and host as the API (the only place the key may go).
func (a AEMET) locate(ctx context.Context, env integration.Env, municipality string) (*url.URL, error) {
	resp, err := get(ctx, env, a.base.JoinPath(dailyPath, municipality).String())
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
func data(ctx context.Context, env integration.Env, u *url.URL) ([]byte, string, error) {
	resp, err := get(ctx, env, u.String())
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
