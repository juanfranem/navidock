# 0014 — Integration contract

Status: accepted (architecture). Security choices that plug into it (secret storage, outbound rules for user URLs, rendering remote text) are open in [ADR 0019](0019-m4-security-decisions.md).

## Context
M4 adds integrations: cards whose content comes from another service (AEMET forecast, RSS/Atom news; later Jellyfin and \*arr in M5, Home Assistant and Frigate in M6, Unraid and YouTube in M7). The roadmap says every built-in integration uses **the same contract external plugins will use in M8**, whose loading and sandboxing model is still open (M8 🔒🏛). Constraints: single static Go binary (`CGO_ENABLED=0`), idle RAM < 50 MB, strict config validation (ADR 0004), the card-type seam `cardTypes` in `internal/config` (ADR 0004: "the seam M4 builds the integration contract on").

Prior art:
- Home Assistant: an integration is a Python package with a JSON `manifest.json` (domain, version, requirements) plus code; settings come from config flows whose forms are generated from a serialised schema ([manifest](https://developers.home-assistant.io/docs/creating_integration_manifest/), [data entry flow](https://developers.home-assistant.io/docs/data_entry_flow_index/)).
- Homarr 1.x: *integrations* are named connections (URL + secrets) and *widgets* reference one or more of them; widget options are declared with a small options builder that drives the form ([docs](https://homarr.dev/docs/category/integrations/)).
- Glance: widgets are compiled into the binary, configured in YAML; data is fetched server-side and cached ([docs](https://github.com/glanceapp/glance/blob/main/docs/configuration.md)).
- Jellyfin plugins are .NET assemblies loaded in-process from a repository manifest ([docs](https://jellyfin.org/docs/general/server/plugins/)) — exactly the "trusted native code" model that a static Go binary cannot (and should not) copy.

What M8 can realistically load is not native Go code (Go's `plugin` package needs cgo, Linux/macOS only, identical toolchain): it will be either a sandboxed module (e.g. WebAssembly) or a declarative manifest. Whatever M8 picks, it can only exchange **data** with the host.

## Options
1. **Go interface with data-only inputs and outputs.** An integration is a Go value with a JSON-serialisable `Manifest` (cards, fields, views, translations) and one `Fetch` method that receives the card's validated options and a host-provided environment (HTTP client, clock) and returns a JSON-serialisable `Value`. Built-ins implement it directly; M8 writes one adapter that implements the same interface by calling into its sandbox.
2. **Per-integration bespoke code everywhere** (own HTTP handler, own Svelte component, own options struct in `config`). Fastest for the first two integrations, but nothing is shared with M8 and every integration touches `config`, `server` and the UI.
3. **Out-of-process protocol now** (every integration, built-ins included, is an HTTP/JSON or stdio service). Ready for M8, but costs a process per integration (RAM budget) and designs M8's sandbox before its security answers.

## Decision
Option 1.

**Packages** (dependency direction, no cycles):
`cmd/navidock` → `internal/integration/builtin` (list of built-ins) → `internal/integration/{aemet,news,…}` → `internal/integration` (leaf: contract types, field schema, value validation, registry, cache) → `internal/outbound`. `internal/config` imports `internal/integration` for field-schema validation; integration packages never import `config` or `server`.

**Contract** (`internal/integration`, contract version **1**):

```go
type Integration interface {
    Manifest() Manifest
    // Fetch returns the value of one card. All network access goes through env.HTTP.
    Fetch(ctx context.Context, card Card, env Env) (Value, error)
}

type Manifest struct {
    ID       string                       `json:"id"`       // ^[a-z][a-z0-9-]{1,30}$, e.g. "aemet", "news"
    Version  string                       `json:"version"`  // semver of this integration
    Contract int                          `json:"contract"` // 1
    Cards    []CardSpec                   `json:"cards"`
    I18n     map[string]map[string]string `json:"i18n"`     // locale → key → text (ADR 0015)
}

type CardSpec struct {
    Type     string        `json:"type"`     // "<manifest id>.<name>", e.g. "aemet.forecast"
    LabelKey string        `json:"labelKey"`
    Fields   []Field       `json:"fields"`   // card options (ADR 0015)
    View     string        `json:"view"`     // "list" | "forecast" (ADR 0017)
    Stat     bool          `json:"stat"`     // values carry a stat summary → "stat" variant allowed
    TTL      time.Duration `json:"-"`        // cache lifetime (ADR 0016); served as "ttlSec"
    W, H     int           `json:"-"`        // default size for new cards; served as "w","h"
}

type Card struct {
    Type    string
    Options json.RawMessage // canonical, already validated against Fields
}

type Env struct {
    HTTP      *http.Client // built by the host with internal/outbound rules (ADR 0018)
    UserAgent string
    Now       func() time.Time
}

type Value struct {
    Stat *Stat          `json:"stat,omitempty"`
    Data json.RawMessage `json:"data"` // shape fixed by CardSpec.View (ADR 0017)
}

// Error carries a stable code the UI translates (ADR 0017).
type Error struct{ Code string; Status int; Err error }
```

Optional extra interface for rules the declarative schema cannot express (e.g. "AEMET municipality code is 5 digits"):

```go
// Problem mirrors config.Problem (path + stable code); config converts it.
type Problem struct{ Path, Code string }

type OptionsValidator interface {
    // Called only after the declarative field checks passed.
    ValidateOptions(cardType string, options json.RawMessage, path string) []Problem
}
```

**Registry.** `integration.NewRegistry(list ...Integration) (*Registry, error)` checks manifests at start-up (ids unique, card types prefixed by the manifest id, fields valid, every `labelKey` present in `en` and `es`) and fails fast. Built-ins are always registered; a manifest error is a programming error caught by a unit test over `builtin.All()`.

**Config (schema v7, M4a).** Integration cards are ordinary cards: `type` is the card type (`"news.feed"`), `options` is validated by the field schema of its `CardSpec` (plus `OptionsValidator`) and re-encoded canonically, as `link` is today. `config.Store` receives the registry when it is created; `config.Validate` keeps working with only `link` when no registry is given (existing tests unchanged). An unknown type stays `unknown_type` (strict, ADR 0004); M8 decides whether uninstalled plugin types are kept as placeholders.

**Contract versioning.** `Contract` is an integer. Additive changes (a new field type, a new view) do not bump it; a breaking change does, and the host then refuses manifests with another number. Built-ins always match.

**What M8 reuses unchanged:** the manifest JSON, field schema, views and value validation, cache and values API, outbound rules, access classes. It adds only an adapter `Integration` and its own loading/sandboxing.

## Consequences
- Adding a built-in integration = one package + fixtures + an entry in `builtin.All()`; no change to `server`, `config` or the UI (generic form and views). This is the recipe the `new-integration` skill documents.
- The host never trusts an integration's output: every `Value` is validated against its view before it is cached or served (ADR 0017), so M8 plugins get the same guarantees for free.
- Integrations cannot render their own UI. Anything a later milestone needs to show must become a host view (ADR 0017); M5–M7 each add the views they need.
- Connections (shared URL + credentials, e.g. one Jellyfin server used by several cards) are not in contract v1's first cut: they arrive with secrets in M4d, after the ADR 0019 answers, as an additive `Manifest.Connection` spec.
