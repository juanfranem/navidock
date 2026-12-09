// Package glances is the built-in "Glances" integration (M14e2): a host's CPU,
// memory, swap, load and disks read from the Glances RESTful API
// (https://glances.readthedocs.io/en/latest/api/restful.html, API 4 and 5).
//
// Glances is open unless it was started with --password; then it wants HTTP
// Basic. The user name is an ordinary connection field and the password the
// secret the host builds the Authorization header from, for the connection's
// own origin only (ADR 0062): this package never sees either. Only GET
// requests to /api/<v>/cpu, mem, memswap, load and fs are sent.
package glances

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 1 << 20
	gib          = 1 << 30
	maxDisks     = 50
	// maxParallel is how many of a card's requests run at once.
	maxParallel = 2
	// Gauge levels (percent) for every gauge of the system card.
	warnPercent  = 75
	errorPercent = 90
	// Disk levels (percent).
	diskWarnPercent  = 85
	diskErrorPercent = 95
)

// Glances implements integration.Integration and ConnectionTester.
type Glances struct{}

// New returns the Glances integration.
func New() Glances { return Glances{} }

// Manifest implements integration.Integration.
func (Glances) Manifest() integration.Manifest {
	server := func(help string) []integration.Field {
		return []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}}
	}
	return integration.Manifest{
		ID: "glances", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "apiVersion", Type: integration.FieldSelect, LabelKey: "apiVersion", HelpKey: "apiVersionHelp", Default: json.RawMessage(`"5"`),
					Choices: []integration.Choice{{Value: "5", LabelKey: "api5"}, {Value: "4", LabelKey: "api4"}}},
				{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", Default: json.RawMessage(`"glances"`), MaxLength: 100},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "password", HelpKey: "passwordHelp",
				In: integration.SecretInBasic, UserField: "username", Optional: true,
			},
		},
		Cards: []integration.CardSpec{{
			Type: "glances.system", LabelKey: "system", View: "gauge",
			TTL: 30 * time.Second, W: 2, H: 2, Fields: server("systemHelp"),
		}, {
			Type: "glances.history", LabelKey: "history", View: "chart",
			TTL: time.Minute, W: 2, H: 2, Fields: server("historyHelp"),
		}, {
			Type: "glances.disks", LabelKey: "disks", View: "status",
			// Mount points can reveal share, user or backup names (ADR 0065).
			TTL: 5 * time.Minute, W: 2, H: 2, Private: true, Fields: server("disksHelp"),
		}},
		I18n: map[string]map[string]string{
			"en": { //nolint:gosec // G101: UI texts, not credentials
				"connection":     "Glances server",
				"server":         "Glances server",
				"url":            "Server address",
				"urlHelp":        "The address of Glances' web server, e.g. http://192.168.1.10:61208, including the sub-path if it sits behind a reverse proxy.",
				"apiVersion":     "API version",
				"apiVersionHelp": "Glances 4.x: choose API 4.",
				"api5":           "API 5",
				"api4":           "API 4",
				"username":       "User name",
				"usernameHelp":   "The user Glances was started with. It is glances unless you changed it. Only needed when Glances has a password.",
				"password":       "Password",
				"passwordHelp":   "Leave the password empty unless Glances was started with --password. NaviDock sends it as HTTP Basic to this address only, and only reads. After a refusal nothing more is sent until you fix the password and press Test (a few requests already on their way may still be refused).",
				"system":         "Glances: system",
				"systemHelp":     "Shows the CPU, memory, swap and load of the host as gauges.",
				"history":        "Glances: history",
				"historyHelp":    "Shows the CPU and memory use as a chart. The chart is kept in memory, starts again after a restart and covers about 150 minutes.",
				"disks":          "Glances: disks",
				"disksHelp":      "Shows how full each file system of the host is.",
				"cpu":            "CPU",
				"memory":         "Memory",
				"swap":           "Swap",
				"load":           "Load",
			},
			"es": { //nolint:gosec // G101: UI texts, not credentials
				"connection":     "Servidor Glances",
				"server":         "Servidor Glances",
				"url":            "Dirección del servidor",
				"urlHelp":        "La dirección del servidor web de Glances, p. ej. http://192.168.1.10:61208, con su subruta si está detrás de un proxy inverso.",
				"apiVersion":     "Versión de la API",
				"apiVersionHelp": "Glances 4.x: elige API 4.",
				"api5":           "API 5",
				"api4":           "API 4",
				"username":       "Usuario",
				"usernameHelp":   "El usuario con el que se arrancó Glances. Es glances salvo que lo cambiaras. Solo hace falta si Glances tiene contraseña.",
				"password":       "Contraseña",
				"passwordHelp":   "Deja la contraseña vacía salvo que Glances se arrancara con --password. NaviDock la envía como HTTP Basic solo a esta dirección, y solo lee. Tras un rechazo no se envía nada más hasta que corrijas la contraseña y pulses Probar (unas pocas peticiones que ya iban de camino aún pueden ser rechazadas).",
				"system":         "Glances: sistema",
				"systemHelp":     "Muestra la CPU, la memoria, el swap y la carga del equipo como indicadores.",
				"history":        "Glances: historial",
				"historyHelp":    "Muestra el uso de CPU y memoria como una gráfica. La gráfica se guarda en memoria, empieza de nuevo tras un reinicio y abarca unos 150 minutos.",
				"disks":          "Glances: discos",
				"disksHelp":      "Muestra lo lleno que está cada sistema de archivos del equipo.",
				"cpu":            "CPU",
				"memory":         "Memoria",
				"swap":           "Swap",
				"load":           "Carga",
			},
		},
	}
}

type connOptions struct {
	URL        string `json:"url"`
	APIVersion string `json:"apiVersion"`
}

// target reads the connection: the base URL (sub-path kept, no query or
// fragment, no trailing slash) and the API version, 5 when none is saved.
func target(c *integration.Connection) (*url.URL, string, error) {
	if c == nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no connection")}
	}
	var o connOptions
	if err := json.Unmarshal(c.Options, &o); err != nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("not an http(s) URL")}
	}
	version := o.APIVersion
	if version == "" {
		version = "5"
	}
	if version != "4" && version != "5" {
		return nil, "", &integration.Error{Code: integration.CodeInvalidOptions, Err: errors.New("unknown API version")}
	}
	u.User = nil
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, version, nil
}

// Fetch implements integration.Integration.
func (Glances) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var plugins []string
	switch card.Type {
	case "glances.system":
		plugins = []string{"cpu", "mem", "memswap", "load"}
	case "glances.history":
		plugins = []string{"cpu", "mem"}
	case "glances.disks":
		plugins = []string{"fs"}
	default:
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
	}
	base, version, err := target(card.Connection)
	if err != nil {
		return integration.Value{}, err
	}
	bodies, errs := getAll(ctx, env, base, version, plugins)
	var data any
	var invalidAll error
	switch card.Type {
	case "glances.system":
		data, invalidAll = systemData(bodies, errs)
	case "glances.history":
		data, invalidAll = historyData(bodies, errs, env)
	default:
		if errs[0] != nil {
			return integration.Value{}, errs[0]
		}
		data, invalidAll = disksData(bodies[0])
	}
	if invalidAll != nil {
		return integration.Value{}, invalidAll
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: GET /api/<v>/cpu,
// which needs the password when Glances has one.
func (Glances) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, version, err := target(&conn)
	if err != nil {
		return err
	}
	body, err := get(ctx, env, base, version, "cpu")
	if err != nil {
		return err
	}
	var c cpu
	if err := json.Unmarshal(body, &c); err != nil || c.Total == nil {
		return invalid(errors.Join(err, errors.New("cpu has no total")))
	}
	return nil
}

// getAll asks for the plugins, at most maxParallel at a time, and returns
// their bodies and errors in the order given.
func getAll(ctx context.Context, env integration.Env, base *url.URL, version string, plugins []string) ([][]byte, []error) {
	bodies := make([][]byte, len(plugins))
	errs := make([]error, len(plugins))
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for i, p := range plugins {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			bodies[i], errs[i] = get(ctx, env, base, version, p)
		}()
	}
	wg.Wait()
	return bodies, errs
}

// get asks for /api/<version>/<plugin> as JSON and returns the body of a 2xx
// answer, read with at most maxBodyBytes. It is always a GET.
func get(ctx context.Context, env integration.Env, base *url.URL, version, plugin string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("api", version, plugin).String(), nil)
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
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

type cpu struct {
	Total *float64 `json:"total"`
}

type mem struct {
	Percent *float64 `json:"percent"`
	Used    *float64 `json:"used"`
}

type memswap struct {
	Percent *float64 `json:"percent"`
	Total   *float64 `json:"total"`
}

type load struct {
	Min1    *float64 `json:"min1"`
	CPUCore *float64 `json:"cpucore"`
}

// percentOf is x rounded to a whole percent and kept within 0-100.
func percentOf(x float64) int64 { return int64(math.Round(min(max(x, 0), 100))) }

func round(x float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(x*p) / p
}

// level is the colour of a gauge of the system card.
func level(percent int64) string {
	switch {
	case percent >= errorPercent:
		return "error"
	case percent >= warnPercent:
		return "warning"
	}
	return ""
}

func decode[T any](body []byte, err error) (T, bool) {
	var v T
	if err != nil || json.Unmarshal(body, &v) != nil {
		return v, false
	}
	return v, true
}

// firstError is the first error in order, or an invalid_response when every
// request worked but none gave a number.
func firstError(errs []error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return invalid(errors.New("the answers hold no numbers"))
}

// systemData builds the gauges of the answers that worked. A failed request
// or a missing number leaves its gauge out; with none left the card fails.
func systemData(bodies [][]byte, errs []error) (any, error) {
	items := []integration.GaugeItem{}
	gauge := func(key string, p int64) integration.GaugeItem {
		return integration.GaugeItem{LabelKey: key, Percent: p, Level: level(p)}
	}
	if c, ok := decode[cpu](bodies[0], errs[0]); ok && c.Total != nil {
		items = append(items, gauge("cpu", percentOf(*c.Total)))
	}
	if m, ok := decode[mem](bodies[1], errs[1]); ok && m.Percent != nil {
		g := gauge("memory", percentOf(*m.Percent))
		if m.Used != nil && *m.Used >= 0 {
			v := round(*m.Used/gib, 1)
			g.Value, g.Unit = &v, "GiB"
		}
		items = append(items, g)
	}
	if s, ok := decode[memswap](bodies[2], errs[2]); ok && s.Percent != nil && s.Total != nil && *s.Total > 0 {
		items = append(items, gauge("swap", percentOf(*s.Percent)))
	}
	if l, ok := decode[load](bodies[3], errs[3]); ok && l.Min1 != nil && l.CPUCore != nil && *l.CPUCore > 0 {
		g := gauge("load", percentOf(100**l.Min1 / *l.CPUCore))
		v := round(max(*l.Min1, 0), 2)
		g.Value = &v
		items = append(items, g)
	}
	if len(items) == 0 {
		return nil, firstError(errs)
	}
	return integration.GaugeData{Items: items}, nil
}

// historyData records the CPU and memory use and returns their series. A
// missing number records nothing for that series.
func historyData(bodies [][]byte, errs []error, env integration.Env) (any, error) {
	series := []integration.ChartSeries{}
	zero, hundred := 0.0, 100.0
	add := func(name, key string, v *float64) {
		if v == nil {
			return
		}
		series = append(series, integration.ChartSeries{
			LabelKey: key, Unit: "%", Min: &zero, Max: &hundred, Points: env.Record(name, *v),
		})
	}
	var c cpu
	if x, ok := decode[cpu](bodies[0], errs[0]); ok {
		c = x
	}
	var m mem
	if x, ok := decode[mem](bodies[1], errs[1]); ok {
		m = x
	}
	add("cpu", "cpu", c.Total)
	add("mem", "memory", m.Percent)
	if len(series) == 0 {
		return nil, firstError(errs)
	}
	return integration.ChartData{Series: series}, nil
}

type fsEntry struct {
	MntPoint string   `json:"mnt_point"`
	Size     *float64 `json:"size"`
	Used     *float64 `json:"used"`
	Percent  *float64 `json:"percent"`
}

// disksData maps the file systems with a size onto rows, sorted by mount
// point and cut at maxDisks.
func disksData(body []byte) (any, error) {
	var list []fsEntry
	if err := json.Unmarshal(body, &list); err != nil || list == nil {
		return nil, invalid(errors.Join(err, errors.New("fs is not a list")))
	}
	rows := make([]integration.StatusRow, 0, len(list))
	for _, e := range list {
		name := strings.TrimSpace(e.MntPoint)
		if name == "" || e.Size == nil || *e.Size <= 0 || *e.Size > 1<<53 {
			continue
		}
		used := min(max(derefOr(e.Used, 0), 0), *e.Size)
		percent := used / *e.Size * 100
		if e.Percent != nil {
			percent = *e.Percent
		}
		state := "ok"
		switch {
		case percent >= diskErrorPercent:
			state = "error"
		case percent >= diskWarnPercent:
			state = "warning"
		}
		rows = append(rows, integration.StatusRow{
			Name: name, State: state, Usage: &integration.Usage{Used: int64(used), Total: int64(*e.Size)},
		})
	}
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int { return strings.Compare(a.Name, b.Name) })
	if len(rows) > maxDisks {
		rows = rows[:maxDisks]
	}
	return integration.StatusData{Items: rows}, nil
}

func derefOr(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}
