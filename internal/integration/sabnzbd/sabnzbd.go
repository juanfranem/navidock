// Package sabnzbd is the built-in "SABnzbd" integration (M14a2): what a
// SABnzbd server is downloading, read through its API
// (https://sabnzbd.org/wiki/configuration/4.5/api). The API key is a connection
// secret the host adds as the apikey query parameter (ADR 0023); this package
// never sees it and only sends GET requests.
package sabnzbd

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// SABnzbd implements integration.Integration and ConnectionTester.
type SABnzbd struct{}

// New returns the SABnzbd integration.
func New() SABnzbd { return SABnzbd{} }

// Manifest implements integration.Integration.
func (SABnzbd) Manifest() integration.Manifest {
	one, most := 1, downloads.MaxLimit
	i18n := downloads.Texts()
	for _, loc := range []string{"en", "es"} { // this card has no "show" option
		delete(i18n[loc], "show")
		delete(i18n[loc], "showDownloading")
		delete(i18n[loc], "showAll")
	}
	for k, v := range map[string]string{
		"connection": "SABnzbd server",
		"server":     "SABnzbd server",
		"url":        "Server address",
		"urlHelp":    "The address you open SABnzbd at, e.g. http://192.168.1.10:8080, including the sub-path if it sits behind a reverse proxy (e.g. https://example.com/sabnzbd).",
		"key":        "API key",
		"keyHelp":    "The full API key, not the NZB key: SABnzbd, Config, General, Security. NaviDock reads; it only pauses or resumes downloads if you turn on Allow actions for this connection.",
		"queue":      "SABnzbd: queue",
		"queueHelp":  "Shows the downloads in the queue with their progress, state and time left; the stat is the current download speed.",
	} {
		i18n["en"][k] = v
	}
	for k, v := range map[string]string{
		"connection": "Servidor SABnzbd",
		"server":     "Servidor SABnzbd",
		"url":        "Dirección del servidor",
		"urlHelp":    "La dirección con la que abres SABnzbd, p. ej. http://192.168.1.10:8080, con su subruta si está detrás de un proxy inverso (p. ej. https://example.com/sabnzbd).",
		"key":        "Clave API",
		"keyHelp":    "La clave API completa, no la clave NZB: SABnzbd, Config, General, Security. NaviDock lee; solo pausa o reanuda descargas si activas Permitir acciones en esta conexión.",
		"queue":      "SABnzbd: cola",
		"queueHelp":  "Muestra las descargas de la cola con su progreso, estado y tiempo restante; la estadística es la velocidad de descarga actual.",
	} {
		i18n["es"][k] = v
	}
	return integration.Manifest{
		ID: "sabnzbd", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryDownloads,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret:      &integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInQuery, Name: "apikey"},
		},
		// The titles are raw release names: guests see nothing (ADR 0062, M14a).
		Private: true,
		Cards: []integration.CardSpec{{
			Type: "sabnzbd.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "queueHelp", Required: true},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(downloads.DefaultLimit))},
			},
		}},
		I18n: i18n,
	}
}

// Fetch implements integration.Integration: Read, in the queue's own order.
func (SABnzbd) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	limit, _, err := downloads.LimitOf(card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	if card.Type != "sabnzbd.queue" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card")}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	snap, err := Read(ctx, card.Connection, env, downloads.Query{Limit: limit, Now: now()})
	if err != nil {
		return integration.Value{}, err
	}
	return downloads.Value(snap.Items, snap.Down)
}

// Read asks for the queue (GET mode=queue, q.Limit slots) and returns its
// slots in the queue's order and the download speed. The upload is always 0 and
// q.Show is ignored: a queue holds unfinished downloads only.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, q downloads.Query) (downloads.Snapshot, error) {
	limit := q.Limit
	if limit < 1 || limit > downloads.MaxLimit {
		limit = downloads.DefaultLimit
	}
	qd, err := queue(ctx, env, conn, limit)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	kb, _ := qd.KBPerSec.float()
	items := make([]downloads.Item, 0, len(qd.Slots))
	for _, s := range qd.Slots {
		if strings.TrimSpace(s.Filename) == "" {
			continue
		}
		state := stateOf(qd.Paused, s.Status)
		it := downloads.Item{Title: s.Filename, State: state}
		// With the whole queue paused no job can be paused or resumed alone
		// (resuming a job leaves the queue paused): no id, no row actions.
		if !qd.Paused {
			it.ID = s.NzoID
		}
		if p, ok := s.Percentage.float(); ok {
			it.Progress = downloads.Percent(p / 100)
		}
		if state == "active" {
			if d, ok := parseTimeLeft(s.TimeLeft); ok && d > 0 {
				it.ETA = q.Now.Add(d).UTC().Format(time.RFC3339)
			}
		}
		items = append(items, it)
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return downloads.Snapshot{Items: items, Down: kb * 1024}, nil
}

// TestConnection implements integration.ConnectionTester: a queue of one slot,
// which needs the key.
func (SABnzbd) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	_, err := queue(ctx, env, &conn, 1)
	return err
}

// num is a number SABnzbd writes as a JSON string or a number.
type num struct {
	s  string
	ok bool
}

func (n *num) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch x := v.(type) {
	case string:
		n.s, n.ok = x, true
	case float64:
		n.s, n.ok = strconv.FormatFloat(x, 'f', -1, 64), true
	}
	return nil
}

func (n num) float() (float64, bool) {
	if !n.ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(n.s), 64)
	return f, err == nil
}

type slot struct {
	NzoID      string `json:"nzo_id"`
	Filename   string `json:"filename"`
	Status     string `json:"status"`
	Percentage num    `json:"percentage"`
	TimeLeft   string `json:"timeleft"`
}

type queueData struct {
	Paused   bool `json:"paused"`
	KBPerSec num  `json:"kbpersec"`
	Slots    []slot
}

// queue asks for the queue and checks the answer.
func queue(ctx context.Context, env integration.Env, conn *integration.Connection, limit int) (queueData, error) {
	base, err := downloads.BaseURL(conn)
	if err != nil {
		return queueData{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := downloads.Get(ctx, env, base, "api", url.Values{
		"mode": {"queue"}, "output": {"json"}, "limit": {strconv.Itoa(limit)},
	})
	if err != nil {
		return queueData{}, err
	}
	var out struct {
		Status *bool           `json:"status"`
		Error  string          `json:"error"`
		Queue  json.RawMessage `json:"queue"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return queueData{}, downloads.Invalid(err)
	}
	if out.Status != nil && !*out.Status {
		if strings.HasPrefix(out.Error, "API Key") {
			return queueData{}, &integration.Error{Code: integration.CodeUpstreamUnauthorized}
		}
		return queueData{}, downloads.Invalid(errors.New("SABnzbd reported an error"))
	}
	var q struct {
		Paused   bool   `json:"paused"`
		KBPerSec num    `json:"kbpersec"`
		Slots    []slot `json:"slots"`
	}
	if len(out.Queue) == 0 || json.Unmarshal(out.Queue, &q) != nil || out.Queue[0] != '{' {
		return queueData{}, downloads.Invalid(errors.New("no queue in the answer"))
	}
	return queueData{Paused: q.Paused, KBPerSec: q.KBPerSec, Slots: q.Slots}, nil
}

// stateOf maps a slot onto the `progress` states (ADR 0024): first match
// wins; anything else has none.
func stateOf(queuePaused bool, status string) string {
	switch {
	case status == "Failed":
		return "error"
	case queuePaused, status == "Paused":
		return "paused"
	}
	switch status {
	case "Queued", "Propagating":
		return "queued"
	case "Downloading", "Fetching", "Grabbing", "Checking", "QuickCheck", "Verifying", "Repairing", "Extracting":
		return "active"
	case "Completed":
		return "done"
	}
	return ""
}

// parseTimeLeft reads SABnzbd's "[D:]H:MM:SS".
func parseTimeLeft(s string) (time.Duration, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 3 || len(parts) > 4 {
		return 0, false
	}
	mult := []int64{1, 60, 3600, 86400}
	var total int64
	for i, p := range parts {
		n, err := strconv.ParseInt(p, 10, 32)
		if err != nil || n < 0 {
			return 0, false
		}
		total += n * mult[len(parts)-1-i]
	}
	return time.Duration(total) * time.Second, true
}
