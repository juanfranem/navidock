# M14e1 — Server: Proxmox VE and Portainer 🔒

## Goal
The user adds a connection to Proxmox VE (address + API token) or Portainer (address + access token) and puts cards on a board that show nodes, virtual machines and containers with their state and memory use, and Portainer environments and their Docker containers.

## Scope
- In:
  - `internal/integration/dockerapi` (unregistered helper, as `arr`): reads a Docker Engine `GET /containers/json` answer into `status` rows. Used here by Portainer and by M14f.
  - Integration `proxmox` (public): cards `proxmox.nodes` and `proxmox.guests` (`status`, stat).
  - Integration `portainer` (public): cards `portainer.environments` and `portainer.containers` (`status`, stat).
  - User docs pages, overview rows, gallery screenshots, nav, e2e flows, en + es texts.
- Out (explicitly deferred): start/stop/restart (actions); Proxmox storage, backups, CPU gauges and RRD charts; Proxmox password/ticket login (tokens only); Portainer stacks, Kubernetes environments, Edge async environments; container CPU/memory (`/containers/{id}/stats` per container is too heavy).

## Depends on
- M13b1: `missing_permission` with a permission name ([ADR 0066](../adr/0066-missing-permission-error.md)), which names Proxmox privileges.
- M12e is listed for M14e in the roadmap; this part does not use `Env.Record` (M14e2 does).

## Upstream API

### Proxmox VE
Source: [Proxmox VE API viewer](https://pve.proxmox.com/pve-docs/api-viewer/) (`apidoc.js`, schema of `/version`, `/nodes`, `/cluster/resources`) and [API tokens](https://pve.proxmox.com/wiki/Proxmox_VE_API#API_Tokens). Auth header: `Authorization: PVEAPIToken=USER@REALM!TOKENID=UUID`. Every answer is `{"data": …}`. Paths under `<connection URL>/api2/json`.

| Use | Request | Fields read |
|---|---|---|
| Test | `GET /api2/json/version` | `version`, `release` |
| Nodes | `GET /api2/json/nodes` | `node`, `status` (`online` \| `offline` \| `unknown`), `mem`, `maxmem` (bytes), `cpu` (fraction), `maxcpu`, `uptime` |
| Guests | `GET /api2/json/cluster/resources?type=vm` | `vmid`, `name`, `node`, `type` (`qemu` \| `lxc`), `status`, `template`, `mem`, `maxmem` |

Both list calls are allowed to every user ("user: all") and return only what the token may audit: without `Sys.Audit` on a node its statistics are missing; without `VM.Audit` a guest is not listed.

### Portainer
Sources: [Portainer API access](https://docs.portainer.io/api/access) (header `X-API-Key`), the `Endpoint` and `DockerSnapshot` structs in [`api/portainer.go`](https://github.com/portainer/portainer/blob/develop/api/portainer.go), and the Docker proxy at `/api/endpoints/{id}/docker/…`. Docker side: [Docker Engine API v1.43](https://docs.docker.com/reference/api/engine/version/v1.43/) (`ContainerSummary`).

| Use | Request | Fields read |
|---|---|---|
| Test, environments | `GET /api/endpoints` | `Id`, `Name`, `Type` (1 Docker, 2 Agent, 4 Edge agent, others not Docker), `Status` (1 up, 2 down, 3 provisioning, 4 error), `Snapshots[0].RunningContainerCount`, `StoppedContainerCount` |
| Containers | `GET /api/endpoints/{id}/docker/containers/json?all=<bool>` | `Id`, `Names[]`, `State` (`created`, `running`, `paused`, `restarting`, `removing`, `exited`, `dead`), `Status` (text, e.g. `Up 2 hours (unhealthy)`) |

## Shared helper `dockerapi`
- `Rows(body []byte, show string) ([]integration.StatusRow, running, total int, err error)`: decodes the array (cap set by the caller), name = first of `Names` without the leading `/` (fallback first 12 characters of `Id`), state: `running` → `running` (→ `warning` when `Status` contains `(unhealthy)`), `paused` → `paused`, `restarting` → `warning`, `dead` → `error`, `created`/`exited`/`removing` → `stopped`, anything else → `unknown`. `show: running` keeps only rows whose upstream `State` is `running` (unhealthy ones included). Sorted by name (case-insensitive), cut to 50; `running`/`total` count before the cut. `Id` must be 12–64 hex characters or the row is skipped.
- Pure functions, table-tested on their own; no HTTP.

## Connections

| Integration | Fields | Secret | Test |
|---|---|---|---|
| `proxmox` | `url` (required, e.g. `https://pve.lan:8006`) | `in: header`, `name: Authorization`, `prefix: PVEAPIToken=`, required | `GET /api2/json/version` |
| `portainer` | `url` (required, e.g. `https://portainer.lan:9443`, sub-path kept) | `in: header`, `name: X-API-Key`, required | `GET /api/endpoints` |

Both allow `InsecureTLS` (self-signed certificates are the default for both). Proxmox help: the secret is the whole token `user@realm!tokenid=secret-uuid`; create it under Datacenter → Permissions → API Tokens and give the user (or the privilege-separated token) the `PVEAuditor` role on `/`. Portainer help: "My account → Access tokens"; the token acts with that user's rights; NaviDock only reads.

## Cards

| Card | Options | Rows | Stat | TTL | Size |
|---|---|---|---|---|---|
| `proxmox.nodes` | `connection` | one per node: name `node`, state `online` → `ok`, `offline` → `error`, else `unknown`; usage `{used: mem, total: maxmem}` when both > 0 | online/total | 1 min | 2×2 |
| `proxmox.guests` | `connection`, `show` (`all` default, `running`), `kind` (`all` default, `qemu`, `lxc`), `node` (text, optional, exact node name) | one per guest (templates skipped): name `name` (fallback the `vmid` as text), state `running` → `running`, `stopped` → `stopped`, `paused`/`suspended` → `paused`, else `unknown`; usage mem/maxmem while running; running first, then name | running/total (after `kind`/`node`, before `show`) | 1 min | 2×3 |
| `portainer.environments` | `connection` | one per environment: name `Name`, state `Status` 1 → `ok`, 2 → `error`, 3 → `warning`, 4 → `error`, else `unknown`; link `<url>/#!/<Id>/docker/dashboard` | up/total | 1 min | 2×2 |
| `portainer.containers` | `connection`, `environment` (number, required, ≥ 1: the id shown in Portainer's address bar), `show` (`all` default, `running`) | `dockerapi.Rows`; link per row `<url>/#!/<env>/docker/containers/<Id>` | running/total | 1 min | 2×3 |

All four use `integration.StatusData` with a summary row (the connection's host name as data text, state `ok`, or `error` when no row is `ok`/`running` and at least one exists) like `unraid.docker`.

**Missing permission (Proxmox)**: `/nodes` answering an empty list, or nodes none of which has `maxmem`, is `missing_permission` with permission `Sys.Audit`. A `403` on `/cluster/resources` is `missing_permission` `VM.Audit`. An empty guest list is a valid empty card (the docs say a token without `VM.Audit` sees none).

## Acceptance criteria
- [x] AC1: `dockerapi.Rows` table tests: every `State`, `(unhealthy)`, names with and without `/`, a bad `Id` skipped, sorting, `show: running`, the 50-row cut with counts taken before it, invalid JSON → error.
- [x] AC2: `proxmox` manifest valid and in `builtin.All()`: connection with `url`, `InsecureTLS`, header secret `Authorization` with prefix `PVEAPIToken=`; every text in en and es. Through `integration.NewFetcher` the fake server sees `Authorization: PVEAPIToken=user@pve!nd=…` and a second server after a redirect sees none; without a secret no request.
- [x] AC3: `proxmox.nodes` maps nodes to rows, states, usage and stat; an empty list or stats-less nodes give `missing_permission` with `Sys.Audit`; passes `CheckValueWith`.
- [x] AC4: `proxmox.guests` requests `cluster/resources?type=vm`, skips templates, applies `kind`, `node` and `show`, maps states, usage and sorting, stat as specified; a `403` gives `missing_permission` `VM.Audit`; passes `CheckValueWith`.
- [x] AC5: Proxmox errors (Fetch and Test): `401` → `upstream_unauthorized`; `404`, `5xx` → `upstream_status`; body over 2 MiB, non-JSON or no `data` → `invalid_response`; every request is a `GET`.
- [x] AC6: `portainer` manifest valid and in `builtin.All()`: connection with `url`, `InsecureTLS`, header secret `X-API-Key`; texts in en and es; the key reaches only the bound origin; Test calls `GET /api/endpoints`.
- [x] AC7: `portainer.environments` maps environments to rows, states, links and stat; `portainer.containers` calls `/api/endpoints/<environment>/docker/containers/json?all=true` (`all=false` for `show: running`), uses `dockerapi.Rows`, builds row links from the connection URL, the environment number and the checked `Id`; both pass `CheckValueWith`.
- [x] AC8: Portainer errors: `401`/`403` → `upstream_unauthorized`; `404` (unknown environment) and `5xx` → `upstream_status`; body over 4 MiB, non-JSON or not an array → `invalid_response`; every request is a `GET` to one of the two paths.
- [x] AC9: Docs: `docs/user/integrations/proxmox.md` (token format, PVEAuditor, privilege-separated tokens, self-signed certificate) and `portainer.md` (access token, rights, environment number), overview rows, gallery entries with screenshots, nav; docs tests and the strict build pass.
- [x] AC10: Playwright against local fakes: add a Proxmox and a Portainer connection (Test works, secrets not in `/api/config`), add `proxmox.guests` and `portainer.containers`, see rows and states in en and es.

## Design notes
- Packages `internal/integration/proxmox`, `internal/integration/portainer`, `internal/integration/dockerapi`; URL connections like `immich`. Bodies capped as in the criteria.
- Public: infrastructure names and states, like `unraid.docker` and `unraid.vms` (M7c). No personal activity.
- Fixtures handcrafted from the API viewer schema, the Portainer structs and the Docker `ContainerSummary`, fictional names, with a `README.md` in each `testdata/`: Proxmox `version.json`, `nodes.json` (online + offline), `nodes-no-stats.json`, `nodes-empty.json`, `resources-vm.json` (qemu, lxc, template, paused); Portainer `endpoints.json` (types 1, 2, 5; statuses 1, 2), `containers.json` (all states, an unhealthy one); `dockerapi/testdata/containers-*.json`.

## Security considerations
- Static tokens in a header, injected by the host and bound to the connection's origin (ADR 0019, ADR 0023); `PVEAPIToken=` is a constant prefix. No new sign-in way: neither milestone relies on ADR 0061 Q9/Q10.
- Read-only: only `GET` to the listed paths; the Portainer Docker proxy is called only at `…/docker/containers/json`. The docs recommend a read-only Proxmox role; Portainer CE has no read-only role, which the help text says.
- Links are built from the connection URL plus validated integers and hex ids.
- Decided in review: `proxmox.nodes` is a private card type (`Private: true`, ADR 0065) because node names are LAN host names that ADR 0050 hides from guests; the other three cards stay public.
- No other open security decision. The PRs get the `security-reviewer` (new integrations holding infrastructure tokens).

## Implementation notes
- Review follow-ups: `GET /api/endpoints?excludeSnapshots=true`; environment `Status` maps only 1 (up, `ok`) and 2 (down, `error`), anything else `unknown` (3 and 4 are not in the documented API).
- `portainer.environments` lists only types 1, 2 and 4 (Kubernetes and Azure are out of scope); `Snapshots` is not read.
- `dockerapi.Rows` counts `running`/`total` over valid containers before `show` and before the 50-row cut; a running but unhealthy container counts as running. Its rows carry the container `Id` in `ID`; Portainer turns it into the link and clears it (no action target).
- A `403` on Proxmox `/nodes` or `/version` stays `upstream_unauthorized`; only `/cluster/resources` maps it to `missing_permission` `VM.Audit`.
- Proxmox stat label and summary name are the connection's host name.

## Risks / open questions
- Not confirmed: exactly which fields `/nodes` drops without `Sys.Audit` (the "no `maxmem` on any node" rule covers both a filtered and a stripped answer); Portainer's `/api/endpoints` pagination defaults on very large installs (the answer is capped at 4 MiB); Portainer environment type 4 (Edge) proxying in async mode, which may answer `5xx`.
