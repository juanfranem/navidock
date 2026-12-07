# 0041 — Unraid through its GraphQL API with an API-key connection

Status: accepted (architecture, M7b–M7c). Key scope guidance and container/VM actions are open security questions in the [M7a spec](../specs/m7a-youtube-channels.md#open-security-decisions-m7).

## Context
The roadmap asks for Unraid array, disks, Docker containers and VMs. Sources:
- **Unraid API** (GraphQL at `http(s)://<server>/graphql`): built into Unraid 7.2+, available on earlier releases through the Unraid Connect plugin (no Connect sign-in needed for local use) ([Unraid API](https://docs.unraid.net/API/)). Authentication with the `x-api-key` header; keys are created in *Settings → Management Access → API Keys* or with `unraid-api apikey --create`; errors come as standard GraphQL `errors` arrays ([How to use the API](https://docs.unraid.net/API/how-to-use-the-api/)).
- Keys carry roles (`ADMIN`, `CONNECT`, `VIEWER`, `GUEST`) and/or `RESOURCE:ACTION` permissions such as `DOCKER:READ_ANY`; Unraid recommends specific permissions over `ADMIN` ([Programmatic API key management](https://docs.unraid.net/API/programmatic-api-key-management/)). `VIEWER` is read access to everything except API keys, which includes config, logs and variables NaviDock never needs.
- The schema ([`generated-schema.graphql`](https://github.com/unraid/api/blob/main/api/generated-schema.graphql)) has what the roadmap names: `array { state capacity { kilobytes { free used total } } parities disks caches }` with per-disk `name`, `status` (`DISK_OK`, `DISK_DSBL`, …), `temp`, `fsSize/fsUsed/fsFree` (KB, strings or BigInt), `isSpinning`; `docker { containers { id names state status autoStart webUiUrl } }` (`RUNNING`/`PAUSED`/`EXITED`); `vms { domains { id name state } }` (`RUNNING`, `SHUTOFF`, `PAUSED`, `CRASHED`, …); `info { os { hostname } }`. Mutations exist for `docker { start stop restart pause unpause }` and `vm { start stop pause resume forceStop reboot reset }`.
- Alternatives: scraping the webGUI (`/Dashboard`, session cookie + CSRF token), reading `/var/local/emhttp/*.ini` through SSH or a companion container, or generic exporters (Glances, node-exporter) that know nothing of the array.

## Options
1. **Unraid GraphQL API, hand-written queries with `net/http` + `encoding/json`.** A connection (`url`, `insecureTls`, secret = API key in the `x-api-key` header, host-injected per ADR 0023); one POST per card with a fixed query string. *Chosen.*
2. **Same API through a GraphQL client library.** Typed queries, but a dependency for four constant queries and no gain in safety.
3. **webGUI scraping / emhttp files.** Works on old releases, but no stable contract, needs a root session or SSH, and breaks on UI changes.

## Decision
Option 1.
- Manifest `unraid`, connection spec: `URLField: "url"` (the address the browser ends at, e.g. `https://tower.local` or the `*.myunraid.net` name), `InsecureTLS: true` allowed (self-signed certificates are common), `Secret{In: header, Name: "x-api-key"}`, `ConnectionTester` running `query { info { os { hostname } } }`.
- Each card sends `POST {url}/graphql` with `Content-Type: application/json` and a constant query (no user text in the query; variables only if a later card needs an id). Responses are decoded into small structs, body ≤ 1 MiB.
- Errors: HTTP status through `integration.StatusError`; a 200 with a GraphQL `errors` entry whose `extensions.code` is `UNAUTHENTICATED` or `FORBIDDEN` (or a message saying so) → `upstream_unauthorized`, any other error with no usable `data` → `invalid_response`; partial data (e.g. VMs disabled, `vms` null with an error) still renders what came back.
- Cards (read-only): `unraid.array` (array state, capacity, parity/data/cache disks) in M7b; `unraid.docker` and `unraid.vms` in M7c. All use the new `status` view ([ADR 0042](0042-status-view.md)). TTL 60 s (local server, cheap queries).
- Redirects: Unraid often redirects `http://tower` to an https `*.myunraid.net` name. The host client follows it, but the key is injected only on the bound origin (ADR 0023) and a 301/302 turns the POST into a GET, so the card ends in `upstream_unauthorized` or `invalid_response`. The connection's help text says to enter the address the browser ends at; no special redirect handling.
- Minimum supported: the API version shipped with Unraid 7.2; fields queried are limited to ones present in that schema. Unknown enum values map to `unknown`, never to an error.

## Consequences
- No new dependency; the Unraid integration is ~4 constant queries plus mapping, tested with JSON fixtures shaped by the published schema.
- Read-only cards need only `ARRAY`, `DISK`, `DOCKER`, `VMS`, `INFO` read permissions; what the panel tells users to create is an open security question (M7 Q2).
- Starting/stopping containers and VMs needs a host-level "card action" contract (write-class route, CSRF, confirmation) that does not exist yet and that M6 (Home Assistant toggles) needs too. It is deferred to M7d and gated on the maintainer's answer (M7 Q3).
- Unraid releases before 7.2 without the Connect plugin are not supported; the card shows `upstream_status` (404 on `/graphql`) with a help text.
