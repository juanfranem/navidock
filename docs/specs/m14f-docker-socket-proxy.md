# M14f — Server: Docker through a socket proxy 🔒

## Goal
A user without Portainer or Unraid puts a card on a board that lists the Docker containers of a host with their state, by pointing NaviDock at a Docker socket proxy they run (read-only, containers only).

## Scope
- In: integration `docker` (public), connection with a URL and no secret, Test, card `docker.containers` (`status`, stat) built on `internal/integration/dockerapi` (M14e1). User docs page with a socket-proxy setup, overview row, gallery screenshot, nav, e2e flow, en + es texts.
- Out (explicitly deferred): start/stop/restart and anything that is not `GET`; images, volumes, networks, `/info`, `/events`, per-container stats; Docker over TLS with client certificates; connecting to a Unix socket; any way for NaviDock itself to mount or reach `/var/run/docker.sock`.

## Depends on
M14e1 (`dockerapi` helper; `missing_permission` from M13b1, ADR 0066).

## Upstream API
Sources: [Docker Engine API v1.43](https://docs.docker.com/reference/api/engine/version/v1.43/) (`GET /containers/json`, `ContainerSummary`, "Versioning": a path without a version prefix uses the daemon's current version), [Tecnativa docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy) (sections such as `CONTAINERS` off by default, `POST=0` allows only `GET`/`HEAD`, refused requests get `403 Forbidden`), [LinuxServer socket-proxy](https://docs.linuxserver.io/images/docker-socket-proxy/) (same variables).

| Use | Request | Fields read |
|---|---|---|
| Test and card | `GET /containers/json?all=true` (card with `show: running`: `all=false`); Test adds `&limit=1` | `Id`, `Names[]`, `State`, `Status` |

No version prefix is sent: Docker 29 refuses API versions below 1.44 while older daemons (Debian's 20.10) do not know 1.44, and socket proxies match paths with or without a prefix. The answer is an array of `ContainerSummary`.

## Connection
- Fields: `url` (required: the proxy's address, e.g. `http://docker-proxy:2375`; sub-path kept). `InsecureTLS` allowed (a proxy behind a self-signed reverse proxy).
- **No secret** (ADR 0061 Q12 = B: "no key"). `Manifest.Connection.Secret` is nil.
- Help text (en/es): "The address of a Docker socket proxy you run, with only containers allowed and POST off (for example Tecnativa's docker-socket-proxy with CONTAINERS=1). Never the Docker socket or the Docker daemon's own port."
- Test: `GET /containers/json?all=true&limit=1` → `200` with a JSON array. A `403` (the proxy refuses containers) is `missing_permission` with permission `CONTAINERS`.

## Card

| Card | View | Options | TTL | Size |
|---|---|---|---|---|
| `docker.containers` | `status`, stat | `connection`, `show` (`all` default, `running`) | 30 s | 2×3 |

Rows from `dockerapi.Rows` (states, unhealthy → `warning`, sorting, 50 cap, counts before the cut). No links (the proxy has no web UI). Summary row: the URL's host name (data text) with `ok`, or `error` when containers exist and none is `running`. Stat: running/total.

## Acceptance criteria
- [ ] AC1: `docker` manifest valid and in `builtin.All()`: public, connection with `url` and `InsecureTLS` and **no** secret spec; texts in en and es including the help text above; the plugin reference and connection dialog show no secret box for it.
- [ ] AC2: The fake proxy records every request: Fetch and Test send only `GET /containers/json` with the query of this spec, no `Authorization`, no `Cookie`, no body; no other path or method is ever used (asserted across all tests of the package).
- [ ] AC3: `docker.containers` maps a fixture with every `State` and an unhealthy container through `dockerapi.Rows`; `show: running` sends `all=false`; summary and stat as specified; passes `CheckValueWith`.
- [ ] AC4: Errors (Fetch and Test): `403` → `missing_permission` `CONTAINERS`; `404`, `5xx` → `upstream_status`; body over 4 MiB, non-JSON or not an array → `invalid_response`; a link-local or metadata address is `blocked_address` with no request (host outbound rules).
- [ ] AC5: NaviDock never reaches a socket: the Dockerfile, the compose examples in the docs and the code contain no `docker.sock` mount for the NaviDock container and no Unix-socket dialer (a docs test greps the NaviDock service blocks of `docs/**/*.yml` and Markdown compose snippets for `docker.sock` outside a proxy service).
- [ ] AC6: Docs: `docs/user/integrations/docker.md` with a compose example of a socket proxy next to NaviDock (proxy on an internal network, not published to the host, `CONTAINERS=1`, `POST=0`, socket mounted `:ro` into the proxy only), the warning not to point NaviDock at the daemon's port 2375 or at a proxy that allows `POST`, what guests see, the refresh rate; overview row, gallery entry with a screenshot, nav; docs tests and the strict build pass.
- [ ] AC7: Playwright against a local fake proxy (`node:http`, answering only `GET /containers/json`, `403` for anything else): add the connection (Test works), add the card, see rows and the stat in en and es.

## Design notes
- Package `internal/integration/docker`, URL connection like `immich`, one request per fetch; the mapping is entirely `dockerapi`.
- Public like `unraid.docker` (M7c) and `portainer.containers` (M14e1): container names and states are infrastructure, not personal activity.
- `docker` is also a common plugin id idea; no current plugin example uses it (checked in `docs/plugins/examples`).
- Fixtures handcrafted from `ContainerSummary`, fictional names, in `internal/integration/docker/testdata/` with a `README.md`: `containers.json`, `containers-running.json`, `containers-empty.json`, `forbidden.txt` (the proxy's 403 body).

## Security considerations
- Relies on ADR 0061 **Q12 = B**: Docker only through a URL to a Docker socket proxy the user runs (for example limited to `GET /containers/json`), read-only, no key; NaviDock never mounts the Docker socket. Implemented by: no secret spec, `GET` to one path only (AC2), no socket dialer or mount (AC5), and docs that set the proxy up read-only and containers-only.
- The user could still type the address of an unprotected daemon (`:2375`); NaviDock only ever sends that one `GET`, and the docs warn against it. Detecting a raw daemon is not attempted (a proxy and a daemon answer the same).
- Outbound rules of ADR 0018/0019 apply unchanged (LAN allowed, link-local and metadata refused).
- No open security decision. The PR gets the `security-reviewer`.

## Risks / open questions
- Not confirmed: that every common socket proxy answers `403` (not `401` or a closed connection) for a refused section; other statuses map to `upstream_status`, which the docs explain. Calling the API without a version prefix is deprecated by Docker ("will be removed in a future release"); when that happens, the integration reads `GET /version` (`ApiVersion`) first, which proxies allow by default.
