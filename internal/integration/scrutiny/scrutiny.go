// Package scrutiny is the built-in "Scrutiny" integration (M19e2): the SMART
// health and temperature of the disks a Scrutiny server watches. Scrutiny has
// no authentication of its own, so the connection is just an address.
package scrutiny

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 1 << 20
	// maxRows is the status view's item limit (ADR 0042).
	maxRows = 50
	maxName = 100
)

// Scrutiny implements integration.Integration and ConnectionTester.
type Scrutiny struct{}

// New returns the Scrutiny integration.
func New() Scrutiny { return Scrutiny{} }

// Manifest implements integration.Integration.
func (Scrutiny) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "scrutiny", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
		},
		Cards: []integration.CardSpec{{
			// Disk models and health describe the user's hardware: signed-in
			// only (ADR 0065).
			Type: "scrutiny.disks", LabelKey: "disks", View: "status", Private: true,
			TTL: 5 * time.Minute, W: 2, H: 3,
			Fields: []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "disksHelp", Required: true}},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Scrutiny server",
				"url":        "Server address",
				"urlHelp":    "The address you open Scrutiny at, e.g. http://192.168.1.10:8080 or https://scrutiny.example.com. Scrutiny has no key; NaviDock only reads.",
				"server":     "Scrutiny server",
				"disks":      "Scrutiny: disks",
				"disksHelp":  "Shows each disk with its SMART health (OK, warning when only Scrutiny's thresholds failed, error when SMART failed) and its temperature. Only signed-in users see it.",
			},
			"es": {
				"connection": "Servidor Scrutiny",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección con la que abres Scrutiny, p. ej. http://192.168.1.10:8080 o https://scrutiny.example.com. Scrutiny no usa clave; NaviDock solo lee.",
				"server":     "Servidor Scrutiny",
				"disks":      "Scrutiny: discos",
				"disksHelp":  "Muestra cada disco con su salud SMART (OK, aviso si solo fallaron los umbrales de Scrutiny, error si falló SMART) y su temperatura. Solo lo ven los usuarios con sesión iniciada.",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (a reverse proxy's) is kept.
func baseURL(c *integration.Connection) (*url.URL, error) {
	if c == nil {
		return nil, errors.New("no connection")
	}
	var o connOptions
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
	u.User = nil
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

func notConfigured(err error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
}

// disk holds the fields of one summary entry the card uses.
type disk struct {
	Device struct {
		Name   string `json:"device_name"`
		Model  string `json:"model_name"`
		Label  string `json:"label"`
		Status *int64 `json:"device_status"`
	} `json:"device"`
	Smart *struct {
		Temp *int64 `json:"temp"`
	} `json:"smart"`
}

// summary is GET /api/summary: the disks keyed by WWN.
func summary(ctx context.Context, env integration.Env, base *url.URL) (map[string]disk, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("api", "summary").String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	var r struct {
		Success bool `json:"success"`
		Data    struct {
			Summary map[string]disk `json:"summary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	if !r.Success || r.Data.Summary == nil {
		return nil, invalid(errors.New("no summary in the answer"))
	}
	return r.Data.Summary, nil
}

// clean makes untrusted text plain: control characters dropped, whitespace
// collapsed, cut to limit characters.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r) || !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}

// state maps Scrutiny's device_status bit set: 0 passed, bit 1 SMART failed,
// bit 2 Scrutiny's own thresholds failed.
func state(status *int64) string {
	switch {
	case status == nil || *status < 0:
		return "unknown"
	case *status&1 != 0:
		return "error"
	case *status != 0:
		return "warning"
	}
	return "ok"
}

var stateOrder = map[string]int{"error": 0, "warning": 1, "unknown": 2, "ok": 3}

func rowOf(wwn string, d disk) integration.StatusRow {
	dev := clean(d.Device.Name, 40)
	name := clean(d.Device.Label, maxName)
	if name == "" {
		name = clean(d.Device.Model, maxName)
	}
	switch {
	case name == "" && dev == "":
		name = clean(wwn, maxName)
	case name == "":
		name = dev
	case dev != "":
		name = clean(name, maxName-len([]rune(dev))-3) + " (" + dev + ")"
	}
	row := integration.StatusRow{Name: name, State: state(d.Device.Status)}
	// Scrutiny reports 0 when it has no reading.
	if d.Smart != nil && d.Smart.Temp != nil && *d.Smart.Temp > 0 && *d.Smart.Temp <= 150 {
		row.Temp = d.Smart.Temp
	}
	return row
}

func statusData(disks map[string]disk) integration.StatusData {
	type keyed struct {
		wwn string
		row integration.StatusRow
	}
	all := make([]keyed, 0, len(disks))
	for wwn, d := range disks {
		all = append(all, keyed{wwn, rowOf(wwn, d)})
	}
	// The WWN is the last tie-break so the order is the same at every refresh.
	sort.Slice(all, func(a, b int) bool {
		ra, rb := all[a].row, all[b].row
		if oa, ob := stateOrder[ra.State], stateOrder[rb.State]; oa != ob {
			return oa < ob
		}
		if na, nb := strings.ToLower(ra.Name), strings.ToLower(rb.Name); na != nb {
			return na < nb
		}
		return all[a].wwn < all[b].wwn
	})
	if len(all) > maxRows {
		all = all[:maxRows]
	}
	rows := make([]integration.StatusRow, len(all))
	for i, k := range all {
		rows[i] = k.row
	}
	return integration.StatusData{Items: rows}
}

// Fetch implements integration.Integration.
func (Scrutiny) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "scrutiny.disks" {
		return integration.Value{}, notConfigured(errors.New("unknown card type"))
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	disks, err := summary(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(statusData(disks))
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: the summary request.
func (Scrutiny) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	_, err = summary(ctx, env, base)
	return err
}
