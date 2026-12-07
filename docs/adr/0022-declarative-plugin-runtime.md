# 0022 — Declarative plugin runtime (HTTP request + JSON mapping)

Status: **proposed** — applies only if the maintainer answers M8 Q1 = A (declarative plugins; see [spec M8a](../specs/m8a-plugin-package.md#open-questions-for-the-maintainer)). If Q1 = B (WebAssembly), this ADR is superseded by a WASM runtime ADR written when M8c starts; ADR 0021 is unaffected either way. Which hosts a plugin may reach (Q5) and whether it may use secrets (Q6) plug into the mechanism below.

## Context
With Q1 = A no third-party code runs: the host interprets a plugin's per-card `fetch` block (ADR 0021 package). It must cover the common homelab case "call a JSON API, show some fields" (Pi-hole, Uptime Kuma status pages, Gitea, Immich stats, a weather API), produce the ADR 0017 view shapes (`list`, `forecast`, `stat`; later views as M5–M7 add them), and stay small enough to implement, test and secure in one milestone.

Prior art: Homepage's `customapi` widget (URL, method, headers, and `mappings` of dotted fields to labels with a `format`, [docs](https://gethomepage.dev/widgets/services/customapi/)); Glance's `custom-api` widget (request plus a Go template over the JSON response, [docs](https://github.com/glanceapp/glance/blob/main/docs/custom-api.md)); JSON Pointer ([RFC 6901](https://www.rfc-editor.org/rfc/rfc6901)).

## Options
1. **Request template + JSON Pointer mapping into the view shape** (closed set of value expressions, no loops other than "for each array element"). Small (~400 lines Go), no new language, output always fits a host view. *Chosen.*
2. **Templates over the response (Glance style).** Very flexible, but a template language is a second language to secure, and its output is text the host would have to re-parse into a view.
3. **An expression language (CEL, JSONata, jq).** Powerful, but each is a sizable dependency and a turing-complete-ish surface for little gain over 1.

## Decision
Option 1. Per card:

```json
"fetch": {
  "url": "{{options.server}}/admin/api.php",
  "query": { "summaryRaw": "", "limit": "{{options.limit}}" },
  "headers": { "Accept": "application/json" },
  "maxBytes": 262144,
  "data": { "items": { "each": "/top_queries", "max": 10,
                       "title": "/domain", "summary": { "path": "/count", "type": "text" } } },
  "stat": { "value": "/dns_queries_today", "unit": { "const": "q" }, "label": { "const": "Pi-hole" } }
}
```

**Request.**
- Method `GET` only (read-only display; POST is an additive change when a need appears).
- `url`: absolute `https://` or `http://` URL template. Placeholders `{{options.<key>}}` only, of fields of type `text`, `number`, `select` or `url`. A `url` field may appear **only at the very start** of the template (it supplies scheme+host+path prefix; it was already validated as an absolute http/https URL by ADR 0015); every other placeholder is percent-escaped as a path segment. Unknown keys → package refused at install.
- `query`: object of name → template (same placeholders, query-escaped); an optional field that is empty or absent drops its parameter.
- `headers`: name → template; names checked against a deny list (`Host`, `Cookie`, `Authorization`, `Proxy-*`, hop-by-hop headers, anything starting with `Sec-`), so a plugin cannot spoof the host's identity or credentials (secrets are Q6).
- `maxBytes` ≤ 2 MiB (default 256 KiB), read with `integration.ReadBody`.
- Response status: 2xx → parse; 401/403 → `upstream_unauthorized`; 429 → `upstream_rate_limited`; other → `upstream_status`. Body must be JSON (`encoding/json`), else `invalid_response`.

**Mapping.** `data` mirrors the card's view shape; `stat` (only when the card spec has `stat: true`) mirrors `integration.Stat`. Each leaf is a *value expression*:
| Expression | Meaning |
|---|---|
| `"/a/b/0"` | JSON Pointer into the current context (the response root, or the current array element inside `each`) |
| `{"const": "text"}` | literal string or number |
| `{"path": "/p", "type": "text"\|"int"\|"time"}` | pointer with explicit conversion: `text` turns numbers/bools into text; `int` rounds numbers or parses numeric strings; `time` accepts RFC 3339, `YYYY-MM-DD`, or Unix seconds/milliseconds (`"unit": "s"\|"ms"`) and emits RFC 3339 |
| `{"count": "/p"}` | length of the array at `/p` (as text for `stat.value`, as int elsewhere) |
| `{"path": "/p", "map": {"upstream": "vocabulary"}, "default": "unknown"}` | enum mapping, e.g. onto the ADR 0017 condition vocabulary |
| `{"concat": ["/a", {"const": " · "}, "/b"]}` | joins up to 8 expressions as text |

Arrays use `{"each": "/pointer", "max": N, <item fields>}` (N ≤ the view's own limit; nesting depth ≤ 2, so `forecast.days` works). A missing pointer yields "absent": optional output fields are left out; an item whose required field is absent is skipped. Then the host's `CheckValue` cleans and validates the result exactly as for built-ins (plain text, limits, http/https URLs only), so a mapping can never produce markup or oversized values.

**Checks at install** (not at fetch): every placeholder refers to an existing field of an allowed type; every expression is well-formed; each `data` key exists in the view shape; `each` only where the view has an array; total `fetch` block ≤ 16 KiB per card.

**Implementation.** One adapter type `plugin.Declarative` implements `integration.Integration` (and `OptionsValidator` is not needed: options are checked by the field schema at fetch time, ADR 0021 Decision 5). It builds requests only through `Env.HTTP` (the host client, ADR 0018), wrapped by a host-side round tripper that enforces the Q5 answer on the first request **and on every redirect**.

## Consequences
- No third-party code runs and no dependency is added; a plugin can do at most what its declared requests and mappings say, which the install preview can show the user verbatim.
- Not covered: APIs needing a login step, request chaining (AEMET's two-step fetch), POST/GraphQL, XML/RSS responses, computed values (sums, ratios). Those stay built-in integrations, or need a later additive runtime feature, or Q1 = B.
- Plugin authors get immediate feedback: the same validator runs at install, and M9's plugin author guide documents the format with the fixtures as examples.
