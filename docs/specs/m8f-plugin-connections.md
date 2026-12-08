# M8f — Plugins: connections & secrets

Design: [ADR 0023](../adr/0023-integration-connections-and-secrets.md) (connections, host-injected secrets, binding), [ADR 0021](../adr/0021-external-plugins-architecture.md) **Q6 = B** (#43: secrets only through connections, injected by the host into requests to that connection's origin, never seen by the plugin), [ADR 0022](../adr/0022-declarative-plugin-runtime.md) (declarative runtime), [M8c spec](m8c-plugin-runtime.md) (destination guard, Q5 = A). Depends on M4d2, M8c.

## Goal
A plugin can let its cards share a connection, like built-in integrations: the user types the server address once, and optionally a secret (API key, token) that the host adds to requests to that address only. The install preview says where the secret is sent.

## Scope
- In: lift the M4d1 loader refusal of `manifest.connection` and `connection` card fields; plugin connections only with `urlField` (a fixed `origin` is Q6 option C and stays refused); `{{connection.<key>}}` placeholders in a card's `fetch`; the destination guard also allows the card's connection origin; secret injection and binding are the M4d2 host mechanism, unchanged; install/update preview shows the connection, where the secret goes and which connection fields each card sends; `en` + `es` strings.
- Out: "Test connection" for plugins (plugins do not implement `ConnectionTester`; the UI already hides the button); a plugin-chosen fixed origin (Q6 option C); any new secret placement besides the existing `header`/`query`.

## Acceptance criteria
- [x] AC1 *(Q6 = B)*: `plugin.Parse` accepts a manifest `connection` with `urlField` (and an optional `secret`) and a required `connection` field in a card spec; it refuses `connection.origin` (`manifest.connection.origin: unsupported_feature`), and every other connection rule is `CheckManifest`'s (urlField names a required `url` field, one connection field per card, required, needs a manifest connection). The declarative check refuses a secret header name a plugin could not set itself, except `Authorization` (identity headers of auth proxies, the host's `-auth-header`): `manifest.connection.secret.name: denied_header`. Plugin cards keep `plugin.MinTTL`. Table test.
- [x] AC2 *(Q6 = B, abuse: placeholder injection)*: `fetch` templates may use `{{connection.<key>}}` naming a field of the manifest connection, only in a card with a `connection` field (`unknown_option` otherwise), with the type rules of `{{options.<key>}}` (text, number, select, url). The connection's url field only at the very start of `url`, followed by `/`, `?` or nothing; any other placeholder in the host part (`https://{{connection.sub}}.example.org/`) or after the url start is `invalid_placement`. At fetch time values come from `Card.Connection.Options`: path values percent-escaped as one segment (`a/b?c` cannot add a path segment or a query), query values query-escaped; a card without its connection is `invalid_options` and sends nothing.
- [x] AC3 *(Q5 + Q6 = B)*: the destination guard also allows `Card.Connection.Origin` (computed by the host from the stored connection, never by the plugin) on the first request and on every redirect hop; another scheme or port of the same host stays `blocked_address` before connecting.
- [x] AC4 *(Q6 = B, abuse: origin mismatch, redirect)*: through the host `Fetcher`, a plugin card's request to the connection origin carries the secret exactly as the connection spec says (header with prefix/suffix, or query parameter), replacing a header or query parameter of that name the plugin set; a redirect from the connection origin to another allowed origin arrives without the secret; a secret saved for another origin or another integration is `missing_secret` and no request is sent.
- [x] AC5 *(abuse: secret in values, errors)*: a value whose JSON contains the bound secret (8 bytes or longer: a shorter one would match ordinary text and JSON keys) is refused with `invalid_value` (every integration, defense in depth: a plugin could map an upstream field that echoes the key); `GET /api/values` never contains the secret, for a value or an error (upstream 401, blocked redirect). Integration code never receives the secret (M4d2, unchanged).
- [x] AC6 *(Q4 + Q6 = B)*: `POST /api/plugins/preview` describes the connection: `connection {labelKey, urlField {key, labelKey}, secret? {labelKey, in, name}}`, and per card `connection: true` when its request starts at the connection address plus `connectionFields` (other connection fields sent). The preview shows "Requests go to the address in “Server” (connection)" and, for a secret, "The secret “API key” is sent only to the address in “Server” of the connection, in the `X-Api-Key` header (or the `key` query parameter); the plugin never sees it". Vitest for the sentences; Playwright for the preview.
- [x] AC7 *(independent)*: end to end in Go: a temp data dir with an installed plugin declaring a connection with a header secret, a config with that connection and a card using it, a secrets store with the secret bound to the connection; `GET /api/integrations` lists the plugin's connection; `GET /api/values` returns the mapped value fetched from `httptest`, the upstream received the secret header, and the response body does not contain the secret.

## Design notes
- `internal/plugin/package.go`: `refuseConnections` becomes `refuseFixedOrigin` (only `connection.origin`); the rest of the checks run.
- `internal/plugin/template.go`: a placeholder is `{{options.<key>}}` or `{{connection.<key>}}`; `tpart` records which. `render` takes both value maps.
- `internal/plugin/fetch.go`: values of the connection placeholders come from `Card.Connection.Options` (canonical, validated by the host with `ResolveConnection`); `origins` adds `Card.Connection.Origin` when the card spec has a connection field.
- `internal/plugin/declarative.go`: `Targets` reports `Connection` (request starts at the connection address) and `ConnectionFields`; `CheckSecretName` reuses the plugin header deny list minus `Authorization`.
- `internal/integration/fetcher.go`: after `CheckValue`, a bound secret's JSON-escaped form found in the marshalled value is `invalid_value`.
- `internal/server/plugins.go`: preview adds `connection` and per-card `connection` / `connectionFields`.
- Web: `PreviewConnection` in `#lib/plugins/api.ts`, sentences in `#lib/plugins/messages.ts`, keys under `plugins.*` in the lazy plugins bundle (`web/src/lib/plugins/i18n`).
- The connections dialog (M4d3) is generic over the catalog: a plugin connection appears there with its `en` labels.

## Security considerations
- Where the secret goes is decided by the host only: the origin comes from the user-typed URL of the stored connection (Q6 = B), binding is (integration, origin, insecureTls) as in M4d2, the secret is added by the fetcher's transport per hop, and the plugin's Fetch never sees it. Plugins cannot declare a fixed origin.
- The destination guard runs before the secret transport, so a request the guard refuses never reaches the secret code. Redirects off the connection origin carry no secret (secret transport) and no plugin headers (ADR 0018 redirect rule).
- Placeholders cannot change the host: only a url field at the start supplies scheme and host; other values are escaped path segments or query values.
- The plugin's header deny list (identity headers, `-auth-header`) also applies to its secret header name, so a plugin cannot make the user's typed secret claim an identity to an auth proxy.
- Residual risk (accepted by Q6 = B): a plugin uses the user's secret against the user's server and can show what it reads there. A value echoing the full secret is refused; partial echoes cannot be detected. Secrets stay bound to the plugin id, so a different plugin later installed under the same id would use them; installing it is the owner's choice after the preview.

## Test strategy
Go table tests over handcrafted manifests and `httptest` upstreams (no network); Fetcher-level tests with an in-memory `SecretSource`; a `cmd/navidock` end-to-end test with a temp data dir; Vitest for preview sentences; Playwright for the preview with intercepted APIs.

## Risks / open questions
- None open: Q6 = B fixes origin, injection and binding; the choices above narrow, never widen, where a secret goes.
