package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/plugin"
	"github.com/juanfranem/navidock/internal/secrets"
)

// pluginDeadline bounds each operation that talks to GitHub (M8d AC9).
const pluginDeadline = 30 * time.Second

// PluginOptions manages installed plugins (ADR 0021, M8d).
type PluginOptions struct {
	Store  *plugin.Store
	GitHub plugin.GitHub
}

// pluginHandlers serve /api/plugins…: write class for every method, and
// only for a signed-in user (Q3 = B), even with login off.
type pluginHandlers struct {
	store   *plugin.Store
	github  plugin.GitHub
	catalog *integration.Catalog
	secrets *secrets.Store // where saved secrets were sent, for previews (#75)
	svc     *auth.Service  // nil: nobody can sign in
	proxy   headerAuth
	proxies TrustedProxies
	busy    sync.Mutex // one change at a time
	// previewing allows one preview at a time: each may download up to 30
	// releases against GitHub's anonymous quota.
	previewing sync.Mutex
}

func (t *routeTable) plugins(p *pluginHandlers) {
	t.writeOnly("/api/plugins", p.root)
	t.writeOnly("/api/plugins/preview", p.preview)
	t.writeOnly("/api/plugins/{id}", p.plugin)
	t.writeOnly("/api/plugins/{id}/check", p.check)
	t.writeOnly("/api/plugins/{id}/update", p.update)
	t.writeOnly("/api/plugins/{id}/rollback", p.rollback)
}

// caller is the signed-in user: a session while login is on, or a user
// named by a trusted proxy. With login off a session cookie does not count.
func (p *pluginHandlers) caller(r *http.Request) (name, via string, ok bool) {
	if p.svc == nil {
		return "", "", false
	}
	a := authHandlers{svc: p.svc, proxy: p.proxy}
	if p.svc.Settings().Enabled {
		return a.caller(r)
	}
	if name, ok := p.proxy.user(r); ok {
		return strings.ToLower(name), byProxy, true
	}
	return "", "", false
}

// signedIn answers 403 login_required when nobody is signed in.
func (p *pluginHandlers) signedIn(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	name, via, ok := p.caller(r)
	if !ok {
		writeError(w, http.StatusForbidden, "login_required", nil)
	}
	return name, via, ok
}

// lock takes the change lock or answers 409 busy.
func (p *pluginHandlers) lock(w http.ResponseWriter) bool {
	if !p.busy.TryLock() {
		writeError(w, http.StatusConflict, "busy", nil)
		return false
	}
	return true
}

func (p *pluginHandlers) logChange(r *http.Request, action string, e plugin.Installed, caller, via string) {
	slog.Info("plugins: "+action, "id", e.ID, "source", e.Source, "version", e.Version, "sha256", e.SHA256,
		"by", caller, "via", via, "ip", p.proxies.clientIP(r))
}

// root answers GET /api/plugins (the list) and POST (install).
func (p *pluginHandlers) root(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if _, _, ok := p.signedIn(w, r); ok {
			p.writeList(w, http.StatusOK)
		}
	case http.MethodPost:
		p.install(w, r)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
	}
}

// plugin answers DELETE /api/plugins/{id}.
func (p *pluginHandlers) plugin(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodDelete) {
		return
	}
	p.remove(w, r, r.PathValue("id"))
}

type pluginJSON struct {
	ID              string `json:"id"`
	Source          string `json:"source"`
	Version         string `json:"version"`
	PreviousVersion string `json:"previousVersion,omitempty"`
	InstalledAt     string `json:"installedAt"`
	NameKey         string `json:"nameKey,omitempty"`
	Error           string `json:"error,omitempty"`
	// Hosts are the installed version's permissions.hosts, so the UI can
	// mark the hosts an update adds (M8e AC6).
	Hosts []string `json:"hosts,omitempty"`
}

// codeNotLoaded marks an installed plugin the catalog does not serve
// (started with -no-plugins).
const codeNotLoaded = "not_loaded"

// writeList answers the installed plugins and their names' i18n (by id,
// then locale).
func (p *pluginHandlers) writeList(w http.ResponseWriter, status int) {
	st, loaded, err := p.store.Load()
	if err != nil {
		slog.Error("plugins: cannot read the installed plugins", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	served := map[string]string{}
	for _, m := range p.catalog.Current().Manifests() {
		served[m.ID] = m.Version
	}
	list := make([]pluginJSON, 0, len(st.Plugins))
	names := map[string]map[string]map[string]string{}
	for _, e := range st.Plugins {
		item := pluginJSON{ID: e.ID, Source: e.Source, Version: e.Version, InstalledAt: e.InstalledAt}
		if e.Previous != nil {
			item.PreviousVersion = e.Previous.Version
		}
		if pkg, ok := loaded.Packages[e.ID]; ok {
			item.NameKey = pkg.NameKey
			item.Hosts = plugin.Hosts(pkg)
			names[e.ID] = textsOf(pkg.Manifest.I18n, pkg.NameKey)
		}
		switch code, broken := p.catalog.Broken(e.ID); {
		case broken:
			item.Error = code
		case loaded.Broken[e.ID] != "":
			item.Error = loaded.Broken[e.ID]
		case served[e.ID] != e.Version:
			item.Error = codeNotLoaded
		}
		list = append(list, item)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]any{"plugins": list, "i18n": names})
}

// textsOf keeps the given keys of each locale.
func textsOf(i18n map[string]map[string]string, keys ...string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for loc, texts := range i18n {
		for _, k := range keys {
			if v, ok := texts[k]; ok {
				if out[loc] == nil {
					out[loc] = map[string]string{}
				}
				out[loc][k] = v
			}
		}
	}
	return out
}

type previewJSON struct {
	ID             string            `json:"id"`
	Version        string            `json:"version"`
	PublishedAt    string            `json:"publishedAt,omitempty"`
	SHA256         string            `json:"sha256"`
	NameKey        string            `json:"nameKey"`
	DescriptionKey string            `json:"descriptionKey"`
	Hosts          []string          `json:"hosts"`
	HostRisks      map[string]string `json:"hostRisks"`
	Cards          []previewCard     `json:"cards"`
	// Connection is the plugin's connection, if it declares one (M8f).
	Connection *previewConnection `json:"connection,omitempty"`
	// SavedSecrets are where the secrets saved for this plugin id and
	// source were sent when they were typed ({} when unknown), so the
	// install and update previews warn when this version sends them
	// elsewhere (#75). A secret is kept when the plugin is removed.
	SavedSecrets []secrets.Placement          `json:"savedSecrets"`
	I18n         map[string]map[string]string `json:"i18n"`
}

// previewConnection says where a plugin connection's requests and secret go:
// the address the user types in its url field (ADR 0021 Q6 = B).
type previewConnection struct {
	LabelKey string         `json:"labelKey"`
	URLField previewField   `json:"urlField"`
	Secret   *previewSecret `json:"secret,omitempty"`
}

// previewSecret is where the host puts the secret: header or query name.
type previewSecret struct {
	LabelKey string `json:"labelKey"`
	In       string `json:"in"`
	Name     string `json:"name"`
}

// previewCard is a card type and where its requests go (M8c review): a
// fixed host, the card's url field or its connection's url field, with the
// other fields sent there.
type previewCard struct {
	Type       string         `json:"type"`
	LabelKey   string         `json:"labelKey"`
	Host       string         `json:"host,omitempty"`
	Scheme     string         `json:"scheme,omitempty"` // of host: "http" or "https"
	URLField   *previewField  `json:"urlField,omitempty"`
	Connection bool           `json:"connection,omitempty"`
	Fields     []previewField `json:"fields"`
	// ConnectionFields are the connection's fields sent (M8f).
	ConnectionFields []previewField `json:"connectionFields"`
}

type previewField struct {
	Key      string `json:"key"`
	LabelKey string `json:"labelKey"`
}

func describe(f *plugin.Fetched) previewJSON {
	pkg := f.Package
	keys := []string{pkg.NameKey, pkg.DescriptionKey}
	targets := plugin.Targets(pkg)
	connLabels := map[string]string{}
	var conn *previewConnection
	if cs := pkg.Manifest.Connection; cs != nil {
		for _, f := range cs.Fields {
			connLabels[f.Key] = f.LabelKey
		}
		conn = &previewConnection{LabelKey: cs.LabelKey, URLField: previewField{Key: cs.URLField, LabelKey: connLabels[cs.URLField]}}
		keys = append(keys, cs.LabelKey, connLabels[cs.URLField])
		if sec := cs.Secret; sec != nil {
			conn.Secret = &previewSecret{LabelKey: sec.LabelKey, In: sec.In, Name: sec.Name}
			keys = append(keys, sec.LabelKey)
		}
	}
	cards := make([]previewCard, len(pkg.Manifest.Cards))
	for i, c := range pkg.Manifest.Cards {
		t := targets[c.Type]
		labels := map[string]string{}
		for _, f := range c.Fields {
			labels[f.Key] = f.LabelKey
		}
		cards[i] = previewCard{Type: c.Type, LabelKey: c.LabelKey, Host: t.Host, Scheme: t.Scheme, Connection: t.Connection,
			Fields: []previewField{}, ConnectionFields: []previewField{}}
		keys = append(keys, c.LabelKey)
		if t.URLField != "" {
			cards[i].URLField = &previewField{Key: t.URLField, LabelKey: labels[t.URLField]}
			keys = append(keys, labels[t.URLField])
		}
		for _, k := range t.Fields {
			cards[i].Fields = append(cards[i].Fields, previewField{Key: k, LabelKey: labels[k]})
			keys = append(keys, labels[k])
		}
		for _, k := range t.ConnectionFields {
			cards[i].ConnectionFields = append(cards[i].ConnectionFields, previewField{Key: k, LabelKey: connLabels[k]})
			keys = append(keys, connLabels[k])
		}
	}
	hosts := plugin.Hosts(pkg)
	return previewJSON{
		ID: pkg.Manifest.ID, Version: pkg.Version, PublishedAt: f.Release.PublishedAt, SHA256: pkg.SHA256,
		NameKey: pkg.NameKey, DescriptionKey: pkg.DescriptionKey, Hosts: hosts, HostRisks: plugin.HostRisks(hosts),
		Cards: cards, Connection: conn, SavedSecrets: []secrets.Placement{}, I18n: textsOf(pkg.Manifest.I18n, keys...),
	}
}

// preview answers POST /api/plugins/preview {source, version?}. DELETE
// reaches it for a plugin whose id is "preview".
func (p *pluginHandlers) preview(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete {
		p.remove(w, r, "preview")
		return
	}
	if !onlyMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Source  string `json:"source"`
		Version string `json:"version"`
	}
	caller, via, ok := p.signedIn(w, r)
	if !ok || !decodeAuthJSON(w, r, &body) {
		return
	}
	if !p.previewing.TryLock() {
		writeError(w, http.StatusConflict, "busy", nil)
		return
	}
	defer p.previewing.Unlock()
	source, err := plugin.ParseSource(body.Source)
	if err != nil {
		writePluginError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pluginDeadline)
	defer cancel()
	cands, f, err := p.github.Preview(ctx, source, body.Version, p.store.Expect)
	if err != nil {
		p.logRefusal(r, err, "", source, versionDigest{Version: body.Version}, caller, via)
		writePluginError(w, err)
		return
	}
	if f == nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "no_compatible_version", "source": source, "versions": cands})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	desc := describe(f)
	if p.secrets != nil {
		desc.SavedSecrets = p.secrets.Placements(desc.ID, integration.PluginSecretSource(source))
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": source, "versions": cands, "plugin": desc})
}

type versionDigest struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// required answers 422 invalid_request for the empty fields.
func required(w http.ResponseWriter, fields map[string]string) bool {
	var ps []config.Problem
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		if strings.TrimSpace(fields[k]) == "" {
			ps = append(ps, config.Problem{Path: k, Code: "required"})
		}
	}
	if len(ps) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "invalid_request", ps)
		return false
	}
	return true
}

// fetchExact downloads version of source and checks it is exactly the
// digest the user confirmed (Q4 = A), then parses it.
func (p *pluginHandlers) fetchExact(ctx context.Context, source string, want versionDigest) (plugin.Package, []byte, error) {
	_, data, err := p.github.Fetch(ctx, source, want.Version)
	if err != nil {
		return plugin.Package{}, nil, err
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(want.SHA256)) {
		return plugin.Package{}, nil, &digestChangedError{actual: hex.EncodeToString(sum[:])}
	}
	expect := p.store.Expect
	expect.Source, expect.Version = source, want.Version
	pkg, err := plugin.Parse(data, expect)
	return pkg, data, err
}

// digestChangedError is a download whose bytes are not the confirmed ones.
type digestChangedError struct{ actual string }

func (e *digestChangedError) Error() string { return "digest_changed: got " + e.actual }

// logRefusal audits a refused download (digest_changed, digest_mismatch)
// like logChange does for changes.
func (p *pluginHandlers) logRefusal(r *http.Request, err error, id, source string, want versionDigest, caller, via string) {
	attrs := []any{"id", id, "source", source, "version", want.Version, "confirmed", want.SHA256,
		"by", caller, "via", via, "ip", p.proxies.clientIP(r)}
	var dc *digestChangedError
	var re *plugin.RemoteError
	switch {
	case errors.As(err, &dc):
		slog.Warn("plugins: refused, digest_changed", append(attrs, "actual", dc.actual)...)
	case errors.As(err, &re) && re.Code == plugin.CodeDigestMismatch:
		slog.Warn("plugins: refused, digest_mismatch", append(attrs, "listed", re.Listed, "actual", re.Actual)...)
	}
}

// install answers POST /api/plugins {source, version, sha256}.
func (p *pluginHandlers) install(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source string `json:"source"`
		versionDigest
	}
	caller, via, ok := p.signedIn(w, r)
	if !ok || !decodeAuthJSON(w, r, &body) || !required(w, map[string]string{"source": body.Source, "version": body.Version, "sha256": body.SHA256}) || !p.lock(w) {
		return
	}
	defer p.busy.Unlock()
	source, err := plugin.ParseSource(body.Source)
	if err != nil {
		writePluginError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pluginDeadline)
	defer cancel()
	pkg, data, err := p.fetchExact(ctx, source, body.versionDigest)
	if err != nil {
		p.logRefusal(r, err, "", source, body.versionDigest, caller, via)
		writePluginError(w, err)
		return
	}
	set, err := p.store.Install(pkg, data)
	if err != nil {
		writePluginError(w, err)
		return
	}
	p.swap(set)
	p.logChange(r, "installed", entry(set, pkg.Manifest.ID), caller, via)
	p.writeList(w, http.StatusCreated)
}

// check answers POST /api/plugins/{id}/check: newer versions, no change.
func (p *pluginHandlers) check(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodPost) {
		return
	}
	if _, _, ok := p.signedIn(w, r); !ok {
		return
	}
	e, err := p.store.Find(r.PathValue("id"))
	if err != nil {
		writePluginError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pluginDeadline)
	defer cancel()
	newer, err := p.github.Newer(ctx, e.Source, e.Version)
	if err != nil {
		writePluginError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"id": e.ID, "version": e.Version, "versions": newer})
}

// update answers POST /api/plugins/{id}/update {version, sha256}.
func (p *pluginHandlers) update(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodPost) {
		return
	}
	var body versionDigest
	caller, via, ok := p.signedIn(w, r)
	if !ok || !decodeAuthJSON(w, r, &body) || !required(w, map[string]string{"version": body.Version, "sha256": body.SHA256}) || !p.lock(w) {
		return
	}
	defer p.busy.Unlock()
	id := r.PathValue("id")
	e, err := p.store.Find(id)
	if err != nil {
		writePluginError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pluginDeadline)
	defer cancel()
	pkg, data, err := p.fetchExact(ctx, e.Source, body)
	if err != nil {
		p.logRefusal(r, err, id, e.Source, body, caller, via)
		writePluginError(w, err)
		return
	}
	set, err := p.store.Update(id, pkg, data)
	if err != nil {
		writePluginError(w, err)
		return
	}
	p.swap(set)
	p.logChange(r, "updated", entry(set, id), caller, via)
	p.writeList(w, http.StatusOK)
}

// rollback answers POST /api/plugins/{id}/rollback.
func (p *pluginHandlers) rollback(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodPost) {
		return
	}
	caller, via, ok := p.signedIn(w, r)
	if !ok || !p.lock(w) {
		return
	}
	defer p.busy.Unlock()
	id := r.PathValue("id")
	set, err := p.store.Rollback(id)
	if err != nil {
		writePluginError(w, err)
		return
	}
	p.swap(set)
	p.logChange(r, "rolled back", entry(set, id), caller, via)
	p.writeList(w, http.StatusOK)
}

func (p *pluginHandlers) remove(w http.ResponseWriter, r *http.Request, id string) {
	caller, via, ok := p.signedIn(w, r)
	if !ok || !p.lock(w) {
		return
	}
	defer p.busy.Unlock()
	e, err := p.store.Find(id)
	if err != nil {
		writePluginError(w, err)
		return
	}
	set, err := p.store.Remove(id)
	if err != nil {
		writePluginError(w, err)
		return
	}
	p.swap(set)
	p.logChange(r, "removed", e, caller, via)
	w.WriteHeader(http.StatusNoContent)
}

func (p *pluginHandlers) swap(set plugin.Set) {
	p.catalog.SwapBroken(set.Registry, set.Broken)
}

func entry(set plugin.Set, id string) plugin.Installed {
	for _, e := range set.State.Plugins {
		if e.ID == id {
			return e
		}
	}
	return plugin.Installed{ID: id}
}

// writePluginError maps plugin, GitHub and store errors to responses.
func writePluginError(w http.ResponseWriter, err error) {
	var rerr *plugin.RemoteError
	var perr *plugin.Error
	switch {
	case errors.As(err, new(*digestChangedError)):
		writeError(w, http.StatusConflict, "digest_changed", nil)
	case errors.As(err, &rerr):
		switch rerr.Code {
		case plugin.CodeSourceNotFound, plugin.CodeVersionNotFound:
			writeError(w, http.StatusNotFound, rerr.Code, nil)
		case plugin.CodeRateLimited:
			body := map[string]any{"error": rerr.Code}
			if !rerr.Reset.IsZero() {
				body["resetAt"] = rerr.Reset.UTC().Format(time.RFC3339)
				w.Header().Set("Retry-After", strconv.Itoa(max(int(time.Until(rerr.Reset).Seconds()), 1)))
			}
			writeJSON(w, http.StatusTooManyRequests, body)
		default:
			slog.Warn("plugins: GitHub", "err", err)
			writeError(w, http.StatusBadGateway, rerr.Code, nil)
		}
	case errors.As(err, &perr):
		code := perr.Code()
		switch {
		case code == plugin.CodeNotInstalled:
			writeError(w, http.StatusNotFound, code, nil)
		case code == plugin.CodeInvalidSource && len(perr.Problems) == 1:
			writeError(w, http.StatusUnprocessableEntity, code, nil)
		case slices.ContainsFunc(perr.Problems, func(p plugin.Problem) bool { return p.Code == plugin.CodeIDTaken }):
			writeError(w, http.StatusConflict, plugin.CodeIDTaken, nil)
		case slices.Contains([]string{plugin.CodeAlreadyInstalled, plugin.CodeTooMany, plugin.CodeNoPrevious, plugin.CodeNotNewer}, code) && len(perr.Problems) == 1:
			writeError(w, http.StatusConflict, code, nil)
		default:
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid_plugin", "problems": perr.Problems})
		}
	default:
		slog.Error("plugins", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}
