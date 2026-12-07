# 0018 — How integrations reach the network, and access classes of the new routes

Status: accepted for the parts below. Which addresses user-given URLs (feeds) may reach, and secret handling, are open in [ADR 0019](0019-m4-security-decisions.md); this ADR only fixes the mechanism those answers plug into.

## Context
Integrations make outbound HTTP requests: to a fixed public API (AEMET) or to URLs the user typed (feeds; later Jellyfin, \*arr, Home Assistant on the LAN). NaviDock already has one set of outbound rules in `internal/outbound` (ADR 0007, 0011, #17, #26: no proxy, link-local and cloud-metadata addresses refused after DNS resolution on every connection, TLS ≥ 1.2, per-phase timeouts, redirects to http/https only, optional `NoLocalAfterPublic`). Every API route must be classified public/read/write for the access gate (ADR 0012); an unclassified route fails the route-table test.

## Options (network)
1. **Host-provided client only**: the host builds `Env.HTTP` with `outbound.NewClient` per fetch; integrations must not create clients or dial themselves. Enforced by a lint rule.
2. **Integrations build their own clients from `outbound.Options`**: flexible, but each integration can pick weaker options and M8 plugins could not be held to it.
3. **A host-side proxy API** (`env.Get(url)` returning bytes): strongest control, but re-implements headers, methods and streaming every integration needs (AEMET needs a header and a two-step fetch; M5/M6 need POST and auth headers).

## Decision (network)
Option 1.
- `Env.HTTP` is built by the host from `outbound.NewClient` with `Timeout` 10 s per phase, `MaxRedirects` 3, under one 20 s deadline per fetch (ADR 0016). Whether `NoLocalAfterPublic` is on for user-given URLs, and anything stricter, is ADR 0019 Q3; the option is a field of the `Fetcher`, set once from the answer. M4b builds one shared client; that option keeps its state per client, so turning it on means building the client per fetch.
- Redirects (M4b review): on a redirect to another host, or from https to http, the host client removes every request header except `Accept`, `Accept-Language` and `User-Agent`, because Go itself only drops `Authorization` and cookies and an integration's key header would follow. `http.Client.Timeout` is the 20 s deadline, as a backstop for an integration that does not pass its context.
- The `forbidigo` linter (ships with golangci-lint, so no new dependency; enabled in `.golangci.yml` by M4a) forbids `http.DefaultClient`, `http.Get/Post/Head`, `net.Dial*` and `&http.Client{` in `internal/integration/...` except in `internal/integration/fetcher.go`. A test also asserts a fake integration's request carries the NaviDock `User-Agent` (it went through the host client).
- Response bodies are read only through `integration.ReadBody(resp, max)` (limit + `invalid_response` when exceeded).
- Integrations with a **fixed upstream** (AEMET) hard-code their HTTPS base URL; tests override it through an unexported constructor parameter pointing at `httptest`. Secrets (AEMET key) are sent only to that fixed host: AEMET's second-step `datos` URL is followed only if its scheme is `https` and its host equals the base URL's host, and the key is never added to it (the `datos` URL is pre-signed). *Amended by [ADR 0023](0023-integration-connections-and-secrets.md): secrets are injected by the host into every request to the bound origin, so the same-origin `datos` request carries the header too; nothing outside that origin ever does.*
- Tests never touch the network (CLAUDE.md): `httptest` servers on `127.0.0.1` are allowed by the outbound rules (loopback is not link-local), fixtures live in each integration's `testdata/`.

## Decision (access classes)
| Route | Class | Why |
|---|---|---|
| `GET /api/integrations` (catalog: manifests, schemas, translations) | protected, *read* (method) | Not secret, but it describes the instance; same class as `GET /api/config`. |
| `GET /api/values?cards=…` | protected, *read* (method) | Same as `/api/status`: only saved cards, outbound traffic bounded by the cache. |
| M4d `GET`/`PUT`/`DELETE /api/connections/{id}/secret` | *write* for every method (`writeOnly`) | Guests must never learn which secrets exist (as `/api/auth/settings`). |
| M4d `POST /api/connections/{id}/test` | *write* (`writeOnly`) | Outbound fetch with values that may not be saved yet, like `POST /api/theme/import`. |

Other methods on these routes → `405` with `Allow`. The route-table test in `internal/server/access_test.go` gains each row in the milestone that adds the route.

## Consequences
- One place (`internal/outbound`) keeps every SSRF rule; integrations inherit fixes automatically.
- M8 plugins can be given the same client (or a host function wrapping it) without new rules.
- A lint rule, not code review, catches an integration that tries to bypass the client.
