# 0023 — Integration connections and host-injected secrets

Status: accepted (architecture). Security choices come from [ADR 0019](0019-m4-security-decisions.md) (#35: `1A 2A 3B 4A(a) 5A 6A`) and, for plugins, [ADR 0021](0021-external-plugins-architecture.md) Q6 = B (#43). Full formats and API: [M4d design](../specs/m4d-connections.md).

## Context
Several cards often talk to the same service with the same credentials (one AEMET key for many towns; one Jellyfin server for "latest", "now playing" and "libraries" in M5; one Home Assistant for many entity cards in M6). ADR 0014 left this as an additive `Manifest.Connection` spec for M4d. ADR 0019 fixed *where* secrets live (`<data>/secrets.json`, 0600), that they are write-only, bound to the origin they were entered for (plain http allowed with a warning), and that skipping TLS checks is a per-connection opt-in. ADR 0021 Q6 = B says plugins get secrets only through connections, injected by the host into requests to that connection's origin, never seen by the plugin. What remains open is the mechanism: how a card refers to a connection, who puts the secret into a request, how the binding is checked, and how the UI saves a secret for a connection that is not saved yet.

Prior art: Homarr 1.x keeps *integrations* (URL + secrets) separate from widgets, which pick one or more ([docs](https://homarr.dev/docs/category/integrations/)); Home Assistant config entries hold URL + token once per service and entities hang off them ([config entries](https://developers.home-assistant.io/docs/config_entries_index/)).

## Decision 1 — Connections live in the config document; cards reference them through a `connection` field
Options:
1. **Top-level `connections` array in `config.json`** (id, integration, name, non-secret options, `insecureTls`), and a new field type `connection` whose value is a connection id. *Chosen.*
2. **Connections in their own data file** (`connections.json`) next to `secrets.json`. Keeps the config simpler, but export/import would lose them, and a card would point at something the config cannot validate.
3. **Card-level attribute** (`card.connection`) instead of a field. Works, but adds a second place where card settings live, the generic form could not place it, and plugin templates (M8f) would need a special case.

Details: a connection's options are validated by the integration's `ConnectionSpec.Fields` with the ADR 0015 field schema; the `connection` field type is additive (no contract bump): at most one per card spec, always required, allowed only if the manifest declares a connection; its value must be the id of a connection **of the same integration** (`unknown_connection` otherwise). A connection still used by a card cannot be removed (the save is refused with `unknown_connection` on the card). Connections of integrations that are not built in are kept like external cards (ADR 0021 Decision 5): opaque options, checked at fetch time. Schema v9, no data migration.

## Decision 2 — The host injects secrets per request; integrations never see them
Options:
1. **Host-side round tripper.** The connection spec declares *where* the secret goes (`header` name with optional constant prefix, or `query` parameter); the fetcher wraps `Env.HTTP` so every request **and every redirect hop** whose origin equals the secret's bound origin gets it, any other request does not. *Chosen.*
2. **Secret passed to `Fetch`** (in `Card` or `Env`); the integration sets the header. Simplest for built-ins, but plugins (Q6 = B) could not be given it, there would be two mechanisms, and binding would depend on each integration's care.
3. **Secret placeholders in request templates** (`{{secret}}`). Only works for declarative plugins.

Consequences: binding (Q4) is enforced in one place, for built-ins and plugins alike; integration code (and its tests) never handles key values; the existing redirect rule (ADR 0018: non-safe headers are dropped when a redirect leaves the first host or goes https → http) stays as a second line. AEMET's second-step `datos` URL is on the same origin as the API, so it now carries the `api_key` header as well; ADR 0018's "the key is never added to it" is relaxed to "the key is sent only to the bound origin", which already holds it.

## Decision 3 — A secret is bound to (integration, origin) and revisioned
`secrets.json` stores, per connection id, the integration id and origin (`scheme://host[:port]`, lower-case, default ports removed) computed **by the server from the stored connection** when the secret is saved, plus a random revision. The secret is used only while both still match the connection; otherwise the card shows `missing_secret` and the panel says "saved for another address, enter it again". Binding to the integration as well as the origin stops a tampered or imported config from handing a Jellyfin token to a plugin pointed at the same server. The revision (not a hash of the value) goes into the cache key (ADR 0016), so replacing a key refetches at once and nothing derived from the value is kept elsewhere. Secrets whose connection id is no longer in the config are deleted after every successful config write.

## Decision 4 — "Test" is an optional integration interface
`ConnectionTester.TestConnection(ctx, conn, env) error` runs one cheap request with the same client and injection as a fetch, under the fetch deadline and semaphore. The catalog marks connections as testable; without it the UI hides the button. It accepts an unsaved draft connection and an unsaved secret (typed in the form); a saved secret is used only if the draft still matches its binding.

## Decision 5 — The panel saves secrets after the document
The editor keeps one draft document saved with one `PUT /api/config` (ADR 0005). A secret typed for a new connection cannot be bound before the connection exists on the server, so the editor keeps "pending secret changes" (set or remove, per connection id) in memory and sends them right after the document saves; failures are shown per connection and never block the document save. Options: secrets saved immediately only for already-saved connections (forces a save in the middle of a dialog), or the secret inside the config PUT (mixes write-only data into the document API). Chosen: pending changes.

## Consequences
- Contract stays version 1: `Manifest.Connection`, the `connection` field type, `Card.Connection` and `ConnectionTester` are additive.
- Integration fetches build their client per fetch (`InsecureTLS` from the connection, `NoLocalAfterPublic` on, ADR 0019 Q3 = B); there is no client pool to keep, at the cost of no keep-alive between fetches (one fetch per card per TTL).
- Plugins can use connections in a later milestone (M8f) by adding `{{connection.<key>}}` placeholders and letting the destination guard allow the connection's origin; injection and binding need no change. Until then the plugin loader refuses manifests that declare a connection. Per Q6 = B a plugin connection must take its origin from a user-typed URL (a fixed origin declared by a plugin would send the key to a plugin-chosen host, which is Q6 option C).

## Amendment (M8f, [spec](../specs/m8f-plugin-connections.md))
Plugin connections shipped as above, with two narrowing additions: a plugin's secret header name follows its own header deny list (identity headers of auth proxies, the host's `-auth-header`), `Authorization` aside; and the fetcher refuses with `invalid_value` any card value that contains the bound secret (8 bytes or longer), for every integration, because an upstream may echo its key and a plugin could map that field onto a card.
