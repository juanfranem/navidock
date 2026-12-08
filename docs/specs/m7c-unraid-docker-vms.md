# M7c — Unraid: Docker containers & VMs (read-only)

Design: [ADR 0041](../adr/0041-unraid-graphql-api.md) (Unraid GraphQL API, constant read queries), [ADR 0042](../adr/0042-status-view.md) (`status` view), [M7b spec](m7b-unraid-array.md) (connection, request and error rules reused as they are). Answers used: [M7 Q3 = A](m7a-youtube-channels.md#open-security-decisions-m7) (least-privilege key recommended, any key accepted). Depends on M7b.

## Goal
A user with an "Unraid server" connection adds an "Unraid: Docker containers" or "Unraid: virtual machines" card and sees every container or VM with its translated state, a link to each container's web UI when it has one, and "running/total" as the card's stat.

## Scope
- In: cards `unraid.docker` and `unraid.vms` in the existing `unraid` manifest (same connection, `status` view, `stat`), two constant read queries, the container web UI link rule below, partial answers (Docker or VMs turned off, a part refused), handcrafted fixtures, Playwright flow, README row.
- Out: start/stop/restart and the optional `id` on status rows (M7d, ADR 0043), container update status, logs, ports, CPU/RAM per container or VM, icons (remote images), Docker Compose stacks/folders.

## Acceptance criteria
- [x] AC1: manifest `unraid` gains `unraid.docker` (label "Unraid: Docker containers") and `unraid.vms` (label "Unraid: virtual machines"): field `connection` (required), view `status`, `stat: true`, TTL 60 s, default size 2×3, help text in `en` and `es`; `integration.NewRegistry(New())` passes; `unraid.array` is unchanged.
- [x] AC2: requests: each card sends one `POST {base}/graphql` with a constant query: docker `query { docker { containers { names state webUiUrl } } info { os { hostname } } }`, vms `query { vms { domains { name state } } info { os { hostname } } }`; no variables, no user text; the test server asserts the key header, that every query starts with `query {` and that no body contains `mutation`.
- [x] AC3: Docker mapping: one row per container, name = first of `names` without the leading `/` (containers without a name dropped), rows sorted by name (case-insensitive), `state` `RUNNING` → `running`, `PAUSED` → `paused`, `EXITED` → `stopped`, anything else → `unknown`; summary = `{name: hostname (fallback: the connection's host), state: "ok"}`; `stat` = `"<running>/<total>"`, label = hostname. The value passes `CheckValue("status", true, …)` unchanged.
- [x] AC4: container web UI link (`webUiUrl`): the placeholders `[IP]` (→ the connection URL's host, IPv6 in brackets) and `[PORT:n]` (→ `n`, only 1–65535) are resolved; the link is kept only when the result is an absolute `http`/`https` URL with a host, no userinfo, ≤ 2048 bytes and no `[`/`]` left outside an IPv6 host; otherwise (empty, `javascript:`, unknown placeholder, bad port, …) the row has no link.
- [x] AC5: VM mapping: one row per domain with a name, sorted by name; `RUNNING`, `IDLE` → `running`; `PAUSED`, `PMSUSPENDED` → `paused`; `SHUTOFF`, `SHUTDOWN` → `stopped`; `CRASHED` → `error`; `NOSTATE` and anything else → `unknown`; summary and `stat` as AC3; no links.
- [x] AC6: partial answers: when `docker.containers` (or `vms.domains`) is missing or null: a GraphQL error with `UNAUTHENTICATED`/`FORBIDDEN` (or that message) → `upstream_unauthorized`; otherwise, when `info` came back (the server answered, the service is turned off — e.g. VMs disabled), the card renders summary `{hostname, "stopped"}`, no items and no stat; otherwise the M7b rules apply (`invalid_response`, HTTP status errors). `Query.info` is non-null in the schema, so a key without Info read permission nulls the whole `data` (→ `upstream_unauthorized`): Info read is required, as the key help text already asks.
- [x] AC7: Playwright: with a local GraphQL server, add "Unraid: Docker containers" and "Unraid: virtual machines" cards; the cards show the translated states, a container web UI link with the placeholder resolved to the connection's host, no link for an unsafe one, the stat row in a list section (`2/5`), a VMs-disabled server shows the "Stopped" summary and no rows; the server saw only POSTed read queries with the key.
- [x] AC8: `go test ./...`, golangci-lint, prettier, eslint, svelte-check, Vitest, build and the full Playwright suite pass; README lists the cards; ROADMAP marks M7c done; initial JS gzip reported. — *Done locally: `go test ./...` (1513, no `-race` on Windows), golangci-lint 0 issues, prettier, eslint, svelte-check, Vitest (519), build, full Playwright (155 passed); initial JS 62.2 kB gzip (no frontend code changed).*

## Design notes
- Same `query` helper as M7b, split so the caller sees the GraphQL errors: `post` decodes `data` and returns the errors; the array card keeps its rules.
- Value: `{"summary":{"name":"tower","state":"ok"},"items":[{"name":"plex","state":"running","url":"http://192.168.1.10:32400/web"}]}`, stat `{"value":"2/3","label":"tower"}`.
- Unraid's `webUiUrl` is the template's WebUI field ("Resolved WebUI URL from template" in the schema). Releases differ in how much they resolve, so NaviDock resolves the two common placeholders itself, and only to the connection's own host: a link never points to a host NaviDock invented. A concrete URL Unraid already resolved (e.g. the LAN IP, or a container on its own `br0` address) is kept as given — it is a link the browser opens, like every `list` link, never fetched by the server.
- Sorting by name gives a stable order across refreshes (Docker lists by creation time); at most 50 rows are kept (ADR 0042).
- "Service off" is detected by shape, not by message text: Unraid's wording for "VMs disabled" is not part of the schema.

## Security considerations
- Constant read queries only; tests assert no `mutation` and no variables. The key stays host-injected (`x-api-key`), never in values or errors.
- Container links come from the server's templates (data a container author wrote): only http(s), no userinfo, `CheckValue` checks them again, rendered as plain `<a>` by `StatusView` (same as M7b/`list`). Placeholders resolve only to the connection host.
- No new outbound target: same connection URL and origin binding as M7b.

## Test strategy
- Fixtures in `internal/integration/unraid/testdata/` handcrafted from [`generated-schema.graphql`](https://github.com/unraid/api/blob/main/api/generated-schema.graphql) (`DockerContainer.names/state/webUiUrl`, `ContainerState`, `VmDomain.name/state`, `VmState`): `docker.json` (running, paused, exited containers; resolved, placeholder and unsafe links), `vms.json` (running, shut off, paused, crashed, unnamed), `vms-disabled.json` (`vms` null + error, `info` present), `docker-forbidden.json` (`docker` null + FORBIDDEN, `info` present); an `info` refusal is `data: null` + FORBIDDEN. Fictional names.
- Table-driven Go tests for the link rule and the state maps; fetches through `httptest`; Playwright e2e extends `web/e2e/unraid.e2e.ts`.

## Risks / open questions
- If an older 7.2 build lacks `webUiUrl`, the docker query fails validation (`invalid_response`); ADR 0041 lists the field as present in the 7.2 schema.
