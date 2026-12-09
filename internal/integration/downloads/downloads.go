// Package downloads is the shared helper of the download-client integrations
// (qBittorrent, Transmission, SABnzbd; M14a, ADR 0062): the speed text, the
// ranking and cutting of items, the connection address, a bounded GET and the
// texts they share. It is not an integration of its own and is not in
// builtin.All().
//
// Credentials are connection secrets the host adds (a key, or a session it
// signs in for); this package never sees them.
package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// MaxBodyBytes caps every response: 50 torrents or a long queue stay well below it.
const MaxBodyBytes = 4 << 20

// Limits of the "limit" option.
const (
	DefaultLimit = 10
	MaxLimit     = 50
)

// Item is one entry of the `progress` view (ADR 0024).
type Item struct {
	// ID is the client's id of the item (torrent hash, nzo_id), the target of
	// its actions (M17b). The merged downloads.queue card leaves it out.
	ID       string `json:"id,omitempty"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
}

// Snapshot is what one client reports: its items in its own order, the
// current download speed and the current upload speed in bytes per second.
// Up is 0 when the client does not report it (SABnzbd).
type Snapshot struct {
	Items    []Item
	Down, Up float64
}

// Query is what a caller asks a client's Read for. Show is "downloading" or
// "all" (SABnzbd ignores it), Limit the most items it asks of the client and
// Now the clock the ETAs count from.
type Query struct {
	Show  string
	Limit int
	Now   time.Time
}

// stateOrder ranks states for display: first to last.
var stateOrder = []string{"active", "error", "warning", "queued", "paused", "done"}

func rank(state string) int {
	if i := slices.Index(stateOrder, state); i >= 0 {
		return i
	}
	return len(stateOrder) // no state: last
}

// Rank orders items by state (active, error, warning, queued, paused, done,
// none), then percent high to low, then title, and keeps the first limit.
func Rank(items []Item, limit int) []Item {
	out := slices.Clone(items)
	slices.SortStableFunc(out, func(a, b Item) int {
		if c := rank(a.State) - rank(b.State); c != 0 {
			return c
		}
		pa, pb := int64(-1), int64(-1)
		if a.Progress != nil {
			pa = *a.Progress
		}
		if b.Progress != nil {
			pb = *b.Progress
		}
		if pa != pb {
			if pa > pb {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Title, b.Title)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Percent turns a 0..1 fraction into a whole percent, rounded and clamped.
func Percent(fraction float64) *int64 {
	if math.IsNaN(fraction) {
		return nil
	}
	p := int64(math.Round(100 * fraction))
	p = min(max(p, 0), 100)
	return &p
}

// Speed formats bytes per second in 1024 steps: B/s, KiB/s, MiB/s, GiB/s; one
// decimal below 100, none from 100 (whole B/s always). The decimal mark is
// "." in every language, as other numeric stats.
func Speed(bytesPerSecond float64) (value, unit string) {
	v := max(bytesPerSecond, 0)
	units := []string{"B/s", "KiB/s", "MiB/s", "GiB/s"}
	i := 0
	for i < len(units)-1 && v >= 1024 {
		v /= 1024
		i++
	}
	// 99.96 rounds to "100.0": from 100 on (after rounding) there is no decimal.
	if i == 0 || math.Round(v*10)/10 >= 100 {
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64), units[i]
	}
	return strconv.FormatFloat(v, 'f', 1, 64), units[i]
}

// SpeedText is Speed as one text: "1.5 MiB/s".
func SpeedText(bytesPerSecond float64) string {
	v, u := Speed(bytesPerSecond)
	return v + " " + u
}

// Value builds the card value: the items as ProgressData and the speed as
// the stat, without a label (the card's name is the fallback).
func Value(items []Item, bytesPerSecond float64) (integration.Value, error) {
	if items == nil {
		items = []Item{}
	}
	data, err := json.Marshal(struct {
		Items []Item `json:"items"`
	}{items})
	if err != nil {
		return integration.Value{}, err
	}
	v, u := Speed(bytesPerSecond)
	return integration.Value{Data: data, Stat: &integration.Stat{Value: v, Unit: u}}, nil
}

// Invalid wraps err as an invalid_response error.
func Invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

type connOptions struct {
	URL string `json:"url"`
}

// BaseURL is the connection's address without query or fragment, user info or
// trailing slash; a sub-path (a reverse proxy's) is kept.
func BaseURL(c *integration.Connection) (*url.URL, error) {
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
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u, nil
}

// Get asks for base + path?query and returns the body of a 2xx answer, read
// with at most MaxBodyBytes. Errors of the host's sign-in come back
// unchanged inside the transport error (errors.As finds the
// *integration.Error), never turned into upstream_unreachable here.
func Get(ctx context.Context, env integration.Env, base *url.URL, path string, query url.Values) ([]byte, error) {
	u := base.JoinPath(strings.Split(path, "/")...)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, serr
	}
	return integration.ReadBody(resp, MaxBodyBytes)
}

// LimitOf reads the "limit" of a card's options.
func LimitOf(raw json.RawMessage) (limit int, show string, err error) {
	var o struct {
		Limit int    `json:"limit"`
		Show  string `json:"show"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return 0, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if o.Limit == 0 {
		o.Limit = DefaultLimit
	}
	if o.Limit < 1 || o.Limit > MaxLimit {
		return 0, "", &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("limit %d out of range", o.Limit)}
	}
	return o.Limit, o.Show, nil
}

// Texts are the en and es texts every download client shares: the card's
// options. Each integration adds its own connection and card texts.
func Texts() map[string]map[string]string {
	return map[string]map[string]string{
		"en": {
			"limit":           "Items shown",
			"show":            "Show",
			"showDownloading": "Unfinished downloads",
			"showAll":         "All torrents",
		},
		"es": {
			"limit":           "Elementos mostrados",
			"show":            "Mostrar",
			"showDownloading": "Descargas sin terminar",
			"showAll":         "Todos los torrents",
		},
	}
}
