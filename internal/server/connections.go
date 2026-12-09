package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/savedsecret"
	"github.com/juanfranem/navidock/internal/secrets"
)

// maxSecretBytes caps a connection secret (ADR 0023 Decision 3).
const maxSecretBytes = 4096

// maxConnectionBody caps the bodies of the secret and test routes.
const maxConnectionBody = 64 << 10

// connectionHandlers serve /api/connections/{id}/secret and …/test
// (ADR 0023 Decisions 3 and 4). No response ever carries a secret value.
type connectionHandlers struct {
	config  *config.Store
	cat     *integration.Catalog
	secrets *secrets.Store
	fetcher *integration.Fetcher
	// writes is held from reading the stored connection to saving its
	// secret, and by config saves from Replace to pruning, so a secret is
	// never saved for a connection a concurrent save just removed.
	writes *sync.Mutex
	// canWrite is checked again once writes is held: the gate ran before the
	// body was read, and login may have been turned on since.
	canWrite func(*http.Request) bool
}

// stored returns the saved connection id.
func (h connectionHandlers) stored(id string) (config.Connection, bool) {
	body, _ := h.config.Get()
	var doc config.Document
	if json.Unmarshal(body, &doc) != nil {
		return config.Connection{}, false
	}
	for _, c := range doc.Connections {
		if c.ID == id {
			return c, true
		}
	}
	return config.Connection{}, false
}

// resolve returns the integration connection c stands for and its secret
// spec; ok is false when the integration is unknown, has no connection, or
// c's options do not fit it.
func resolve(reg *integration.Registry, c config.Connection) (integration.Connection, *integration.SecretSpec, bool) {
	m, _, found := reg.Integration(c.Integration)
	if !found || m.Connection == nil {
		return integration.Connection{}, nil, false
	}
	conn, err := integration.ResolveConnection(m.Connection, c.ID, c.Options, c.InsecureTLS)
	return conn, m.Connection.Secret, err == nil
}

// boundSecret returns the saved secret of conn if it is still bound to it
// (integration.Secret.BoundTo; ADR 0019 Q4 = A, ADR 0023 #75).
func boundSecret(store *secrets.Store, reg *integration.Registry, integrationID string, conn integration.Connection) (integration.Secret, bool) {
	source, bindable := reg.SecretSource(integrationID)
	// The placement it was saved under comes from savedsecret: an address is
	// used only as an address and a key never as one (ADR 0063 Decision 3).
	s, ok := savedsecret.Source{Store: store}.Secret(conn.ID)
	var spec *integration.SecretSpec
	if m, _, found := reg.Integration(integrationID); found && m.Connection != nil {
		spec = m.Connection.Secret
	}
	if !bindable || !ok || !s.BoundToSpec(integrationID, source, conn, spec) {
		return integration.Secret{}, false
	}
	return s, true
}

// secretState is the body of GET …/secret.
type secretState struct {
	Set       bool       `json:"set"`
	Matches   *bool      `json:"matches,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	// PlainHTTP is true for a saved address that starts with http://, so the
	// plain-http warning stays visible after saving; the address itself and its
	// host are never served (ADR 0063 Decision 5).
	PlainHTTP bool `json:"plainHttp,omitempty"`
}

func (h connectionHandlers) state(c config.Connection) secretState {
	info, ok := h.secrets.Info(c.ID)
	if !ok {
		return secretState{}
	}
	reg, _ := h.cat.Snapshot()
	conn, spec, resolved := resolve(reg, c)
	_, bound := boundSecret(h.secrets, reg, c.Integration, conn)
	matches := resolved && spec != nil && bound
	at := info.UpdatedAt
	st := secretState{Set: true, Matches: &matches, UpdatedAt: &at}
	if matches && spec.In == integration.SecretInAddress {
		if s, ok := (savedsecret.Source{Store: h.secrets}).Secret(c.ID); ok {
			st.PlainHTTP = strings.HasPrefix(s.Value, "http://")
		}
	}
	return st
}

// secret serves GET, PUT and DELETE /api/connections/{id}/secret.
func (h connectionHandlers) secret(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodPut, http.MethodDelete:
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	var body struct {
		Value *string `json:"value"`
	}
	if r.Method == http.MethodPut {
		// Read before taking the lock, so a slow client holds up no config save.
		if !readJSON(w, r, &body) {
			return
		}
		if code := checkSecret(body.Value); code != "" {
			writeError(w, http.StatusUnprocessableEntity, "invalid_secret", []config.Problem{{Path: "value", Code: code}})
			return
		}
	}
	if r.Method != http.MethodGet {
		h.writes.Lock()
		defer h.writes.Unlock()
		if h.canWrite != nil && !h.canWrite(r) {
			writeUnauthenticated(w)
			return
		}
	}
	c, ok := h.stored(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown_connection", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, h.state(c))
	case http.MethodDelete:
		if err := h.secrets.Delete(c.ID); err != nil {
			slog.Error("deleting a connection secret", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPut:
		reg, _ := h.cat.Snapshot()
		conn, spec, resolved := resolve(reg, c)
		source, bindable := reg.SecretSource(c.Integration)
		if !resolved || spec == nil || !bindable {
			writeError(w, http.StatusUnprocessableEntity, "no_secret", nil)
			return
		}
		// The origin, source and placement come from the stored connection
		// and the installed integration, never from the client.
		value, origin, placement := *body.Value, conn.Origin, secrets.PlacementOf(spec)
		if spec.In == integration.SecretInAddress {
			addr, code := normalizeAddress(value)
			if code != "" {
				writeError(w, http.StatusUnprocessableEntity, "invalid_secret", []config.Problem{{Path: "value", Code: code}})
				return
			}
			// The address is its own destination: its origin is what the
			// store keeps beside it, and the placement says it is an address.
			value, origin, placement = addr.value, addr.origin, secrets.Placement{In: integration.SecretInAddress}
		}
		if err := h.secrets.SetFrom(c.ID, c.Integration, source, origin, conn.InsecureTLS, placement, value); err != nil {
			slog.Error("saving a connection secret", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		writeJSON(w, http.StatusOK, h.state(c))
	}
}

// maxAddressBytes caps an address secret (ADR 0063 Decision 2).
const maxAddressBytes = 2048

// address is a checked and normalised address secret.
type address struct{ value, origin string }

// normalizeAddress checks an address secret and returns it as it is stored,
// or a problem code (ADR 0063 Decision 2): webcal(s):// becomes https://, a
// fragment is dropped, and no user name or password is accepted. The value is
// never repeated in an answer.
func normalizeAddress(v string) (address, string) {
	switch {
	case len(v) > maxAddressBytes:
		return address{}, config.CodeTooLong
	case strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }):
		return address{}, config.CodeInvalidFormat
	}
	v, _, _ = strings.Cut(v, "#")
	u, err := url.Parse(v)
	if err != nil || u.User != nil || u.Opaque != "" || !strings.HasPrefix(strings.ToLower(v), u.Scheme+"://") {
		return address{}, config.CodeInvalidURL
	}
	// The scheme is compared without case and stored in lower case.
	v = u.Scheme + v[len(u.Scheme):]
	switch u.Scheme {
	case "https", "http":
	case "webcal", "webcals":
		v = "https" + v[len(u.Scheme):]
		u.Scheme = "https"
	default:
		return address{}, config.CodeInvalidURL
	}
	origin, ok := integration.Origin(u)
	if !ok {
		return address{}, config.CodeInvalidURL
	}
	return address{value: v, origin: origin}, ""
}

// checkSecret returns the problem code of a secret value, "" when valid.
func checkSecret(v *string) string {
	switch {
	case v == nil || *v == "":
		return config.CodeRequired
	case len(*v) > maxSecretBytes:
		return config.CodeTooLong
	case !utf8.ValidString(*v) || strings.ContainsFunc(*v, unicode.IsControl):
		return config.CodeInvalidFormat
	}
	return ""
}

// test serves POST /api/connections/{id}/test: it checks a draft connection
// with the integration's tester, before or without saving it.
func (h connectionHandlers) test(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	var body struct {
		Connection *config.Connection `json:"connection"`
		Secret     *string            `json:"secret"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Connection == nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_config", []config.Problem{{Path: "connection", Code: config.CodeRequired}})
		return
	}
	draft := *body.Connection
	draft.ID = r.PathValue("id")
	reg, _ := h.cat.Snapshot()
	if problems := checkDraft(reg, draft); len(problems) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "invalid_config", problems)
		return
	}
	_, impl, _ := reg.Integration(draft.Integration)
	tester, ok := impl.(integration.ConnectionTester)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "not_testable", nil)
		return
	}
	conn, spec, _ := resolve(reg, draft)
	var secret *integration.Secret
	switch {
	case spec == nil:
	case body.Secret != nil:
		if code := checkSecret(body.Secret); code != "" {
			writeError(w, http.StatusUnprocessableEntity, "invalid_secret", []config.Problem{{Path: "secret", Code: code}})
			return
		}
		typed, in := *body.Secret, ""
		if spec.In == integration.SecretInAddress {
			addr, code := normalizeAddress(typed)
			if code != "" {
				writeError(w, http.StatusUnprocessableEntity, "invalid_secret", []config.Problem{{Path: "secret", Code: code}})
				return
			}
			typed, in = addr.value, integration.SecretInAddress
		}
		// A typed secret goes only to the draft's own origin.
		// Its source is the integration's, so a plugin's typed password is
		// refused where a built-in's is signed in (ADR 0062 Decision 7).
		source, bindable := reg.SecretSource(draft.Integration)
		if !bindable {
			writeError(w, http.StatusUnprocessableEntity, "no_secret", nil)
			return
		}
		secret = &integration.Secret{Integration: draft.Integration, Source: source, Origin: conn.Origin, InsecureTLS: conn.InsecureTLS, Value: typed, In: in}
	default:
		// A saved secret is used only while the draft keeps its binding, so
		// this route cannot send it to another server.
		if s, ok := boundSecret(h.secrets, reg, draft.Integration, conn); ok {
			secret = &s
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	if info := h.fetcher.TestConnection(r.Context(), tester, conn, spec, secret); info != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": testError{Code: info.Code, Status: info.Status}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type testError struct {
	Code   string `json:"code"`
	Status int    `json:"status,omitempty"`
}

// checkDraft validates a draft connection with the rules of a saved one,
// reporting paths under "connection". Only a built-in integration with a
// connection can be tested.
func checkDraft(reg *integration.Registry, draft config.Connection) []config.Problem {
	doc := config.Document{Version: config.CurrentVersion, Connections: []config.Connection{draft}}
	var out []config.Problem
	for _, p := range config.ValidateWith(doc, reg) {
		if rest, ok := strings.CutPrefix(p.Path, "connections[0]"); ok {
			out = append(out, config.Problem{Path: "connection" + rest, Code: p.Code})
		}
	}
	if len(out) == 0 {
		if m, _, found := reg.Integration(draft.Integration); !found || m.Connection == nil {
			out = append(out, config.Problem{Path: "connection.integration", Code: config.CodeUnknownType})
		}
	}
	return out
}

// readJSON decodes a small JSON request body strictly into v, writing the
// error response and returning false when it cannot.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONLimit(w, r, v, maxConnectionBody)
}

// readJSONLimit is readJSON for a body of at most limit bytes.
func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, config.CodeTooLarge, nil)
			return false
		}
		writeError(w, http.StatusBadRequest, "bad_request", nil)
		return false
	}
	if err := config.DecodeStrict(data, v); err != nil {
		writeError(w, http.StatusBadRequest, config.CodeInvalidJSON, nil)
		return false
	}
	return true
}
