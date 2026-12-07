# M4d — Integrations: connections & secrets (design, split into M4d1–M4d3)

Design: [ADR 0023](../adr/0023-integration-connections-and-secrets.md). Security answers: [ADR 0019](../adr/0019-m4-security-decisions.md) (#35: `1A 2A 3B 4A(a) 5A 6A`); plugins: [ADR 0021](../adr/0021-external-plugins-architecture.md) Q6 = B (#43). Builds on M4a–M4c. Independent of M3e (OIDC).

## Goal
A user can create a named connection to a service (URL and options, or a fixed upstream such as AEMET), store its API key once from the panel without ever seeing it again, test it, and point any number of cards of that integration at it. Keys stay in `<data>/secrets.json`, are sent only to the address they were entered for, and never appear in the config, its export, API answers or logs.

## Split
M4d is more than one reasonable PR (~3000 changed lines with tests), so it ships in three mergeable steps:

| Sub-milestone | Spec | Depends on | Ships |
|---|---|---|---|
| **M4d1** — Connections: contract & config (server) | [m4d1](m4d1-connections-config.md) | M4c | `Manifest.Connection`, `connection` field type, schema v9 `connections`, `Card.Connection` passed to `Fetch`, per-fetch client (`insecureTls`, no local after public), plugin loader refuses connections. No secrets yet; no visible change (no built-in declares a connection). |
| **M4d2** — Secrets: store, API & injection (server) | [m4d2](m4d2-secrets.md) | M4d1 | `internal/secrets` (`secrets.json`), `GET/PUT/DELETE /api/connections/{id}/secret`, `POST /api/connections/{id}/test`, host injection bound to (integration, origin), `missing_secret`, pruning, no-leak tests. |
| **M4d3** — Connections dialog (UI) | [m4d3](m4d3-connections-ui.md) | M4d2 | "Connections" dialog with secret field (Saved · Replace · Remove), Test, http and TLS warnings, `connection` field in `SchemaForm`, pending secrets saved after the document, `missing_secret` text. |

Plugin connections (templates `{{connection.<key>}}`, guard allowing the connection origin) are **M8f**, after M4d2 and M8c.

## Contract additions (`internal/integration`, contract stays 1)

```go
type Manifest struct {
    // … existing fields …
    // Connection, when set, lets the integration's cards share a connection.
    Connection *ConnectionSpec `json:"connection,omitempty"`
}

type ConnectionSpec struct {
    LabelKey string  `json:"labelKey"`           // e.g. "connection" → "AEMET OpenData"
    Fields   []Field `json:"fields"`             // non-secret options, 0–10, ADR 0015 types except "connection"
    URLField string  `json:"urlField,omitempty"` // key of a required "url" field: the connection's origin
    Origin   string  `json:"origin,omitempty"`   // fixed upstream origin, e.g. "https://opendata.aemet.es"
    // InsecureTLS lets a connection skip certificate checks (ADR 0019 Q6 = A).
    // Only with URLField; never for fixed upstreams.
    InsecureTLS bool        `json:"insecureTls"`
    Secret      *SecretSpec `json:"secret,omitempty"`
    Testable    bool        `json:"testable"` // served by the catalog: implements ConnectionTester; not declared
}

type SecretSpec struct {
    LabelKey string `json:"labelKey"`
    HelpKey  string `json:"helpKey,omitempty"`
    In       string `json:"in"`               // "header" | "query"
    Name     string `json:"name"`             // header name or query parameter
    Prefix   string `json:"prefix,omitempty"` // header only, e.g. "Bearer "
}

// FieldConnection is the new field type: value = id of a connection of the same integration.
const FieldConnection = "connection"

type Card struct {
    Type       string
    Options    json.RawMessage
    Connection *Connection // nil unless the card spec has a "connection" field
}

type Connection struct {
    ID          string
    Options     json.RawMessage // canonical, validated against ConnectionSpec.Fields
    InsecureTLS bool
    Origin      string // derived by the host: URLField's origin or the fixed Origin
    SecretRev   string // M4d2: revision of the bound secret, "" if none (cache key only)
}

// Optional: integrations whose connection can be checked cheaply.
type ConnectionTester interface {
    TestConnection(ctx context.Context, conn Connection, env Env) error
}
```

Registry checks (start-up for built-ins; `plugin` package checks reuse them):
- exactly one of `URLField` / `Origin`; `URLField` names a `url` field with `required: true`; `Origin` is `https://host[:port]` with no path, query or fragment (`http://` only with a loopback IP literal, so tests can use `httptest`);
- `InsecureTLS` only with `URLField`;
- `Secret.In` is `header` or `query`; header `Name` is an RFC 9110 token and not in the deny list (`Host`, `Cookie`, `Content-Length`, `Transfer-Encoding`, `Connection`, `Upgrade`, `TE`, `Trailer`, `Keep-Alive`, `User-Agent`, `Proxy-*`, `Sec-*`; `Authorization` **is** allowed: the host sets it, plugins' own headers still may not); query `Name` matches `^[A-Za-z0-9_.-]{1,64}$`; `Prefix` ≤ 32 printable ASCII characters, header only;
- labels (`LabelKey`, `HelpKey`, field labels) exist in `en` and `es` (built-ins);
- a card spec has at most one `connection` field, it is `required`, and only if the manifest has `Connection`; `connection` is not allowed inside `ConnectionSpec.Fields` nor as `list` items.

Shared field cases (`internal/integration/testdata/fields-cases.json`) gain the `connection` type: value is a string matching the config id pattern `^[A-Za-z0-9_-]{1,32}$` (`invalid_format`), `required` (`required`). Whether the id exists is a document rule (below), not a field rule.

## Config schema v9 (`internal/config`)

```json
{
  "version": 9,
  "connections": [
    { "id": "Ae7kQ2pX", "integration": "aemet", "name": "AEMET", "options": {} },
    { "id": "Jf3mN8wZ", "integration": "jellyfin", "name": "Jellyfin", "insecureTls": true,
      "options": { "url": "https://jellyfin.lan:8920" } }
  ],
  "boards": [ … { "id": "c9Tr4Ve6", "type": "aemet.forecast", "w": 2, "h": 2,
                  "options": { "connection": "Ae7kQ2pX", "municipality": "28079" } } … ]
}
```
- `Document.Connections []Connection` (`json:"connections,omitempty"`), migration 8 → 9 is a no-op; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows.
- `Connection`: `id` (config id pattern, unique among connections), `integration` (manifest id pattern), `name` (required, ≤ 100), `insecureTls` (bool, omitted when false), `options` (object). At most **50** connections.
- Built-in integration with a connection spec: `options` validated and canonicalised by `ConnectionSpec.Fields` (paths `connections[i].options.<key>`); `insecureTls: true` when the spec does not allow it → `invalid_format` at `connections[i].insecureTls`. Built-in without a connection spec → `unknown_type` at `connections[i].integration`. Not a built-in id → *external connection* (ADR 0021 Decision 5): options are an object ≤ 8 KiB, depth ≤ 16, kept canonically, checked at fetch time.
- A `connection` field of a built-in card must name a connection whose `integration` is the card's integration id → otherwise `unknown_connection` at `….options.<key>`. (External cards keep opaque options; their reference is checked at fetch time in M8f.)
- Export/import carry connections (non-secret); secrets never.

## Secrets (`internal/secrets`, M4d2)

`<data>/secrets.json`, mode 0600, written with `atomicfile.WriteFile`, never exported, never logged, read once at start (missing = empty; unreadable or invalid → start-up fails with the file name, like `auth.json`):

```json
{
  "version": 1,
  "secrets": {
    "Ae7kQ2pX": { "integration": "aemet", "origin": "https://opendata.aemet.es",
                  "value": "eyJhbGciOi…", "rev": "4f9c1e7a20b3d865", "updatedAt": "2026-12-07T10:00:00Z" }
  }
}
```
- Value: 1–4096 bytes, printable characters only (no control characters, so it can never split a header); leading/trailing spaces trimmed.
- `rev`: 8 random bytes (hex) generated on every set.
- Origin = `scheme://host[:port]`, scheme and host lower-cased, IDNA as `net/url` leaves it, default ports (`:80` for http, `:443` for https) removed. Computed by the server from the **stored** connection (its `URLField` value or the spec's `Origin`), never taken from the request.
- Usable ⇔ entry exists ∧ `entry.integration == connection.integration` ∧ `entry.origin == current origin`. Otherwise the connection's cards show `missing_secret` without fetching.
- After every successful config write (`PUT /api/config`, import) and at start, entries whose id is not a connection in the stored document are deleted.
- `Store` API: `Status(id)`, `Set(id, integration, origin, value)`, `Delete(id)`, `Retain(ids)`, `Secret(id) (integration.Secret, bool)`, `Generation() uint64` (bumped on every change; the values card index rebuilds when it changes).

## HTTP API (M4d2)

All routes `writeOnly` (write class for every method, ADR 0018), CSRF as other unsafe methods, other methods → `405` with `Allow`, `Cache-Control: no-store`. `{id}` must be a connection in the **stored** config → else `404 unknown_connection`.

| Route | Request | Response |
|---|---|---|
| `GET /api/connections/{id}/secret` | – | `200 {"set":false}` or `{"set":true,"matches":true,"updatedAt":"…"}` (`matches:false` = saved for another address or integration) |
| `PUT /api/connections/{id}/secret` | `{"value":"…"}` (body ≤ 8 KiB, strict JSON) | `200` with the GET shape; `422 {"error":"invalid_secret","details":[{"path":"value","code":"required"\|"too_long"\|"invalid_format"}]}`; `422 {"error":"no_secret"}` if the integration is unknown or declares no secret |
| `DELETE /api/connections/{id}/secret` | – | `204` (also when nothing was set) |
| `POST /api/connections/{id}/test` | `{"connection":{…same shape as in the document…},"secret":"…"?}` (body ≤ 16 KiB) | `200 {"ok":true}` or `{"ok":false,"error":{"code":"upstream_unauthorized","status":401}}`; `422 {"error":"invalid_config","details":[…]}` (paths `connection.…`) for an invalid draft; `422 {"error":"not_testable"}` when the integration has no tester |

Errors use the existing `writeError` shape `{"error": code, "details"?: [problems]}`. For `test`, the path `{id}` may also be a connection that is not saved yet (then there is no saved secret): the 404 rule does not apply, `{id}` must equal `connection.id`. Secret used: the body's `secret` if given (validated as above); else the saved one only if it matches the **draft's** integration and origin; else `missing_secret` when the spec declares a secret.

## Fetching (M4d1 + M4d2)
- `config` → values card index: for a card with a `connection` field, `Card.Connection` is filled from the stored connection (canonical options, `insecureTls`, origin, secret revision). The cache key (`integration.Key`) adds the connection id, its canonical options, `insecureTls` and `SecretRev`.
- The fetcher builds the client **per fetch** with `outbound.Options{Timeout: 10 s, MaxRedirects: 3, InsecureTLS: conn.InsecureTLS, NoLocalAfterPublic: true}` (Q3 = B, Q6 = A), keeps the User-Agent and redirect-header rules, and (M4d2) wraps the transport with the injector: for each request and redirect hop, if `origin(req.URL) == secret.origin` it sets the header (`Prefix + value`) or the query parameter on a clone; otherwise nothing. At fetch time the fetcher re-reads the secret and checks binding and revision; a mismatch → `missing_secret`.
- `ConnectionTester` runs through the same client and injection, the 20 s deadline and the 4-fetch semaphore.
- Error texts, `ErrorInfo`, logs and `/api/values` never contain the secret; the injector clones the request so the caller's URL (used in Go's `*url.Error`) never carries a query secret.

## Security considerations, mapped to the answers
- **Q1 = A** (M4d2): `secrets.json` 0600 via the shared atomic writer; never in `config.json`, `/api/config` or the export; test asserts file mode on Unix and that the export contains no secret.
- **Q2 = A** (M4d2/M4d3): no route returns a value; GET returns `set`/`matches`/`updatedAt` only; the form shows "Saved · Replace · Remove"; the password input is cleared after save, `autocomplete="off"`, never put in the draft document or `localStorage`.
- **Q3 = B** (M4d1): every integration fetch uses `NoLocalAfterPublic`; LAN URLs typed by the user still work.
- **Q4 = A, 4.1(a)** (M4d2/M4d3): binding to (integration, origin) computed server-side, enforced by the injector on every hop and re-checked at fetch; editing the URL host/scheme/port or importing a config with another origin → `missing_secret` until re-entered; plain `http` allowed, the form shows a warning when the connection URL is `http:` and a secret is set or typed.
- **Q5** does not apply (no remote content).
- **Q6 = A** (M4d1/M4d3): `insecureTls` only on connections whose spec allows it (user URL); refused for fixed upstreams (AEMET) and impossible for feeds (no connection); same wording and warning as the link-status opt-in.
- **ADR 0021 Q6 = B**: plugins cannot declare connections until M8f (loader refuses `manifest.connection` and `connection` fields with `unsupported_feature`); in M8f a plugin connection must use `urlField` (no plugin-chosen fixed origin).
- With login off anyone who can edit the config can replace or remove a secret or point a connection elsewhere, but cannot read a secret or make NaviDock send it to another origin.
