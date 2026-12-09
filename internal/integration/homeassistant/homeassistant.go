// Package homeassistant is the built-in "Home Assistant" integration: the
// state of a list of entities (M6a, ADR 0030), and switching the allowed
// ones (M6b, ADR 0043, actions.go). The long-lived
// access token is a connection secret the host injects as
// `Authorization: Bearer …` (ADR 0023, ADR 0033 Q1); this package never
// sees it.
package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxEntities  = 20
	maxBodyBytes = 256 << 10
	// workers is how many states are asked for at once (ADR 0030).
	workers = 4
)

// entityID is what Home Assistant accepts as an entity id: domain.object_id.
var entityID = regexp.MustCompile(`^[a-z0-9_]+\.[a-z0-9_]+$`)

// HomeAssistant implements integration.Integration, OptionsValidator and
// ConnectionTester.
type HomeAssistant struct{}

// New returns the Home Assistant integration.
func New() HomeAssistant { return HomeAssistant{} }

// Manifest implements integration.Integration.
func (HomeAssistant) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "homeassistant", Version: "1.2.0", Contract: integration.ContractVersion, Category: integration.CategoryHome,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "access", HelpKey: "accessHelp",
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ",
			},
		},
		Cards: []integration.CardSpec{{
			// LAN service without quotas: states change by the second (ADR 0032).
			Type: "homeassistant.entities", LabelKey: "entities", View: "entities", Stat: true,
			TTL: 15 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "instance", Required: true},
				{Key: "entities", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxEntities,
					MaxLength: 255, LabelKey: "entityIds", HelpKey: "entitiesHelp", Required: true},
			},
		}, cameraSpec(), historySpec()},
		I18n: map[string]map[string]string{
			"en": {
				"connection":          "Home Assistant",
				"url":                 "Address",
				"urlHelp":             "Address of Home Assistant, e.g. http://homeassistant.local:8123",
				"access":              "Long-lived access token",
				"accessHelp":          "Create a long-lived access token in Home Assistant (your profile → Security). Use a dedicated Home Assistant user: the token can do anything that user can. NaviDock can switch only the entities you put on a card, and only lights, switches, input booleans, fans, scenes, scripts and buttons.",
				"entities":            "Home Assistant entities",
				"instance":            "Home Assistant",
				"entityIds":           "Entities",
				"entitiesHelp":        "Entity ids, e.g. sensor.living_room_temperature (Settings → Entities in Home Assistant)",
				"cameraCard":          "Home Assistant camera",
				"camera":              "Camera entity",
				"cameraHelp":          "The camera's entity id, e.g. camera.front_door (Settings → Entities in Home Assistant).",
				"historyCard":         "Home Assistant history",
				"historyEntities":     "Sensors",
				"historyEntitiesHelp": "Up to four numeric sensors, e.g. sensor.living_room_temperature (Settings → Entities in Home Assistant). Home Assistant keeps their history in its own database.",
				"hours":               "Hours of history",
				"hoursHelp":           "How far back the lines go, from 1 to 48 hours. Home Assistant must still keep that much history (10 days by default).",
			},
			"es": {
				"connection":          "Home Assistant",
				"url":                 "Dirección",
				"urlHelp":             "Dirección de Home Assistant, p. ej. http://homeassistant.local:8123",
				"access":              "Token de acceso de larga duración",
				"accessHelp":          "Crea un token de acceso de larga duración en Home Assistant (tu perfil → Seguridad). Usa un usuario de Home Assistant dedicado: el token puede hacer todo lo que puede ese usuario. NaviDock solo puede accionar las entidades que pongas en una tarjeta, y solo luces, interruptores, booleanos de entrada, ventiladores, escenas, scripts y botones.",
				"entities":            "Entidades de Home Assistant",
				"instance":            "Home Assistant",
				"entityIds":           "Entidades",
				"entitiesHelp":        "Ids de entidad, p. ej. sensor.living_room_temperature (Ajustes → Entidades en Home Assistant)",
				"cameraCard":          "Cámara de Home Assistant",
				"camera":              "Entidad de la cámara",
				"cameraHelp":          "El id de entidad de la cámara, p. ej. camera.front_door (Ajustes → Entidades en Home Assistant).",
				"historyCard":         "Historial de Home Assistant",
				"historyEntities":     "Entidades numéricas",
				"historyEntitiesHelp": "Hasta cuatro entidades numéricas, p. ej. sensor.living_room_temperature (Ajustes → Entidades en Home Assistant). Home Assistant guarda su historial en su propia base de datos.",
				"hours":               "Horas de historial",
				"hoursHelp":           "Hasta dónde llegan las líneas, de 1 a 48 horas. Home Assistant debe conservar ese historial (10 días por defecto).",
			},
		},
	}
}

type options struct {
	Entities []string `json:"entities"`
}

// ValidateOptions implements integration.OptionsValidator: every entry must
// be an entity id.
func (HomeAssistant) ValidateOptions(cardType string, raw json.RawMessage, path string) []integration.Problem {
	switch cardType {
	case cameraType:
		return validateCamera(raw, path)
	case historyType:
		return validateHistory(raw, path)
	}
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	for i, id := range o.Entities {
		if !entityID.MatchString(id) {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.entities[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (HA behind a reverse proxy's /ha) is kept.
func baseURL(c *integration.Connection) (*url.URL, error) {
	if c == nil {
		return nil, errors.New("no connection")
	}
	var o struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(c.Options, &o); err != nil {
		return nil, err
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("not an http(s) URL")
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration: GET /api/states/<id> for each
// entity, at most four at a time, rows in the configured order. A missing
// entity is a not_found row; any other failure fails the card.
func (HomeAssistant) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	switch card.Type {
	case cameraType:
		return fetchCamera(ctx, card, env)
	case historyType:
		return fetchHistory(ctx, card, env)
	}
	var o options
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if err != nil || berr != nil || len(o.Entities) == 0 || len(o.Entities) > maxEntities {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
	}
	for _, id := range o.Entities {
		if !entityID.MatchString(id) {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("entity id %q", id)}
		}
	}
	rows, err := fetchAll(ctx, env, base, o.Entities, climateUnit(ctx, env, base, o.Entities))
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(integration.EntitiesData{Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: stat(rows)}, nil
}

// fetchAll asks for every entity with a pool of workers. The first error
// stops the requests not yet sent; a refused token wins over other errors,
// so the card says what to fix.
func fetchAll(ctx context.Context, env integration.Env, base *url.URL, ids []string, tempUnit string) ([]integration.Entity, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	rows := make([]integration.Entity, len(ids))
	var (
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if firstErr == nil || unauthorized(err) && !unauthorized(firstErr) {
			firstErr = err
		}
		cancel()
	}
	next := make(chan int)
	for range min(workers, len(ids)) {
		wg.Go(func() {
			for i := range next {
				row, err := fetchOne(ctx, env, base, ids[i], tempUnit)
				if err != nil {
					fail(err)
					continue
				}
				rows[i] = row
			}
		})
	}
send:
	for i := range ids {
		select {
		case next <- i:
		case <-ctx.Done():
			break send
		}
	}
	close(next)
	wg.Wait()
	if firstErr == nil && ctx.Err() != nil {
		firstErr = ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return rows, nil
}

func unauthorized(err error) bool {
	var e *integration.Error
	return errors.As(err, &e) && e.Code == integration.CodeUpstreamUnauthorized
}

// fetchOne reads one state object; 404 is a not_found row.
func fetchOne(ctx context.Context, env integration.Env, base *url.URL, id, tempUnit string) (integration.Entity, error) {
	if ctx.Err() != nil {
		return integration.Entity{}, ctx.Err()
	}
	u := base.JoinPath("api", "states", url.PathEscape(id))
	status, body, err := get(ctx, env, u.String())
	if err != nil {
		return integration.Entity{}, err
	}
	if status == http.StatusNotFound {
		return integration.Entity{ID: id, Name: id, Status: "not_found", Kind: "sensor", Icon: "generic"}, nil
	}
	if serr := integration.StatusError(status); serr != nil {
		return integration.Entity{}, serr
	}
	so, err := parseState(body)
	if err != nil {
		// One state object NaviDock cannot read: only its row is unavailable.
		return toEntity(id, stateObject{EntityID: id, State: "unavailable"}, tempUnit), nil
	}
	return toEntity(id, so, tempUnit), nil
}

// climateUnit is the temperature unit of the instance, GET /api/config's
// unit_system.temperature, asked once and only when a climate entity is on
// the card (state objects of thermostats carry no unit). Any failure gives
// "": the rows then show no unit and the card still works.
func climateUnit(ctx context.Context, env integration.Env, base *url.URL, ids []string) string {
	if !slices.ContainsFunc(ids, func(id string) bool { return strings.HasPrefix(id, "climate.") }) {
		return ""
	}
	status, body, err := get(ctx, env, base.JoinPath("api", "config").String())
	if err != nil || status < 200 || status > 299 {
		return ""
	}
	var c struct {
		UnitSystem struct {
			Temperature string `json:"temperature"`
		} `json:"unit_system"`
	}
	if json.Unmarshal(body, &c) != nil {
		return ""
	}
	return strings.TrimSpace(c.UnitSystem.Temperature)
}

// TestConnection implements integration.ConnectionTester: GET /api/, which
// answers {"message": "API running."} to a valid token.
func (HomeAssistant) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	u := base.JoinPath("api")
	u.Path += "/"
	if u.RawPath != "" {
		u.RawPath += "/"
	}
	status, body, err := get(ctx, env, u.String())
	if err != nil {
		return err
	}
	if serr := integration.StatusError(status); serr != nil {
		return serr
	}
	var msg struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &msg); err != nil || msg.Message != "API running." {
		return invalid(errors.Join(err, errors.New("not the Home Assistant API")))
	}
	return nil
}

// get asks for u as JSON and returns the status and the body, read with at
// most maxBodyBytes (only for 2xx answers).
func get(ctx context.Context, env integration.Env, u string) (int, []byte, error) {
	return getLimit(ctx, env, u, maxBodyBytes)
}

// getLimit is get with another body limit (the history answer is larger).
func getLimit(ctx context.Context, env integration.Env, u string, limit int64) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_ = resp.Body.Close()
		return resp.StatusCode, nil, nil
	}
	body, err := integration.ReadBody(resp, limit)
	return resp.StatusCode, body, err
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
