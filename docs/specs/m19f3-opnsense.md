# M19f3 — New integrations: OPNsense (pfSense on hold) 🔒

Third part of M19f (network; [M19f1](m19f1-technitium.md) holds the [open security questions](m19f1-technitium.md#open-security-questions), asked in [#190](https://github.com/juanfranem/navidock/issues/190)). Builds on [ADR 0080](../adr/0080-rates-from-counters.md) (traffic rates from counters with `Env.Record`), [ADR 0062](../adr/0062-basic-and-session-sign-in.md) (host-side Basic, credential gate, per-origin budget), [ADR 0059](../adr/0059-chart-and-gauge-views.md) (`chart`), [ADR 0024](../adr/0024-media-views.md) (`list` with `level`).

**Decisions (maintainer, [#190](https://github.com/juanfranem/navidock/issues/190): Q1 A, Q2 A, Q3 A, Q4 A, Q5 A):** Q2 = A: the API key is the Basic user field (a normal connection field), the API secret the write-only secret, credential gate and budget as for every Basic secret; no two-secret connection. Q3 = A: pfSense stays out of M19f (no supported API to use today; the roadmap keeps a pfSense line to revisit when Netgate documents its API). Q1, Q4 and Q5 do not touch OPNsense.

## Goal
An OPNsense user adds a connection (address, API key, API secret) and puts **OPNsense: gateways** (each gateway's state, delay and loss) and **OPNsense: traffic** (download/upload of one interface over time) cards on a board.

## Scope
- In (after Q2): integration `opnsense` (`internal/integration/opnsense`, category `network`, private), cards `opnsense.gateways` (`list`) and `opnsense.traffic` (`chart`, stat); user docs, i18n `en` + `es`, one Playwright flow.
- Out: pfSense (Q3); firmware updates, CPU/memory, firewall states, DHCP leases, top talkers (`traffic/top`, holds client addresses), the `traffic/stream` event stream (ADR 0080 option 2); any write (gateway toggles, reboots).

## Upstream API
Sources: [API how-to](https://docs.opnsense.org/development/how-tos/api.html) (key/secret per user, `-u key:secret`, JSON), [Routes API](https://docs.opnsense.org/development/api/core/routes.html) and [Diagnostics API](https://docs.opnsense.org/development/api/core/diagnostics.html) (paths), and for answer shapes the core sources [`GatewayController.php`](https://github.com/opnsense/core/blob/master/src/opnsense/mvc/app/controllers/OPNsense/Routes/Api/GatewayController.php) + [`gateway_status.php`](https://github.com/opnsense/core/blob/master/src/opnsense/scripts/routes/gateway_status.php) and [`traffic_stats.php`](https://github.com/opnsense/core/blob/master/src/opnsense/scripts/interfaces/traffic_stats.php).

| Use | Request | Fields read |
|---|---|---|
| Test, gateways | `GET /api/routes/gateway/status` | `status` (`ok`/`failed`), `items[].name`, `status` (`none`, `down`, `force_down`, `delay`, `loss`, `delay+loss`, other = pending), `delay`, `loss` (texts such as `1.2 ms`, `0.0 %`, `~`) |
| traffic | `GET /api/diagnostics/traffic/interface` | `interfaces.<key>.name`, `inbytes`, `outbytes` (numbers or numeric strings) |

## Cards

| Card | View | Options | TTL | Size |
|---|---|---|---|---|
| `opnsense.gateways` | `list`, `stat: true` | `connection` | 30 s | 2×2 |
| `opnsense.traffic` | `chart`, `stat: true` | `connection`, `interface` (text, default `wan`, ≤ 32, `^[a-z0-9_]+$`) | 30 s | 2×2 |

- **gateways**: one item per gateway, title = `name`, `source` (the line under the title; `list` has no subtitle) = `delay · loss` (texts as given, `~` items left out), `none` → no level, `delay`/`loss`/`delay+loss` → `warning`, `down`/`force_down` → `error`, other → `info` ("pending"). Errors first, then warnings, then the rest by name; at most 20. Stat: `online/total` (online = `none`). `status: failed` with no items → empty list with "No gateways".
- **traffic**: ADR 0080 with the chosen interface key; series `down` (`inbytes`) and `up` (`outbytes`) in Mbit/s, two decimals, `min` 0; stat = current download, `Mbit/s`. Unknown interface key → `invalid_response` and the docs list how to find the key (*Interfaces → Overview*, the lowercase identifier such as `wan`, `lan`, `opt1`).

## Acceptance criteria (assume Q2 = A)
- [x] AC1 *(manifest)*: `opnsense` in `builtin.All()` (category `network`), `Private`, `ConnectionTester`; connection = `url` + `key` (text, ≤ 128, label "API key") + `InsecureTLS` + **required** secret `{in: basic, userField: key}` labelled "API secret"; both cards; every text in `en` and `es`; help asks for a dedicated user whose only privileges are the gateway status and traffic pages, and says the secret is shown once by OPNsense.
- [x] AC2 *(credential)*: through `integration.NewFetcher`, requests to the bound origin carry `Authorization: Basic base64(key:secret)` built by the host; a redirect to a second server arrives without it; no secret → `missing_secret`, no request; a `401` closes the credential gate (a second fetch sends nothing) and counts in the per-origin budget. Test calls the gateway status and passes only on `status: ok`.
- [x] AC3 *(gateways)*: one fixture item per status maps as above, ordering, cut to 20, stat, `~` texts left out, `failed` → "No gateways"; passes `CheckValueWith`.
- [x] AC4 *(traffic)*: with a fake recorder, two fetches 30 s apart give the expected Mbit/s; first fetch, a hole, a counter that went down, and `Δt ≤ 0` give a `nil` point and no stat; numeric strings and numbers both parse; an unknown interface is `invalid_response`; passes `CheckValueWith`.
- [x] AC5 *(errors)*: `401` → `upstream_unauthorized`; `403` → `missing_permission` (naming the page privilege); `404`/`5xx` → `upstream_status`; non-JSON, the HTML login page, body over 1 MiB → `invalid_response`; every request is a `GET`.
- [x] AC6 *(docs and e2e)*: `docs/user/integrations/opnsense.md` (user + privileges + key/secret steps, interface key, refresh, chart starts empty, guests see nothing, pfSense not supported and why), tile, gallery entries with screenshots, nav; docs tests and strict build pass. Playwright against a local fake OPNsense (`node:http`, checks Basic): add the connection, add both cards, see their values in `en` and `es`.

## Design notes
- Package modelled on `nzbget` (Basic via the host, one `get` helper, `ReadBody` cap 1 MiB). Counters decode with a small type that accepts a JSON number or a numeric string.
- Series names: `in.total`, `out.total`, `down`, `up` (ADR 0080; the value carries `down` and `up` only).

## Test strategy
Fixtures handcrafted from the PHP sources above (fictional names, RFC 5737 addresses) in `internal/integration/opnsense/testdata/` with a `README.md`: `gateways.json` (one per status, one with `~`), `gateways-failed.json`, `traffic-1.json`, `traffic-2.json` (30 s later, larger counters), `traffic-reset.json` (smaller counters), `traffic-strings.json`, `login-page.html`. Go table tests with an `httptest` fake that checks the Basic header, through `integration.NewFetcher` with an in-memory `SecretSource`; a fake recorder with a fake clock. Playwright fake in the test file. No network.

## Security considerations
- Depends on **Q2**: with A, nothing new in the host (Basic as ADR 0061 Q9 = A, ADR 0062; the API key is the Basic user field, the API secret the write-only secret). B would need a two-secret connection, designed in a new ADR before this part starts.
- Private: gateway names describe the network (their addresses are never put in a value); the traffic card holds rates only. GET only; nothing on OPNsense is changed.
- The PR gets the `security-reviewer`.

## Risks / open questions
- Gateway status values come from the PHP source, not a published schema; unknown values map to `info`.
- `traffic/interface` reports enabled non-virtual interfaces only; a VLAN or PPPoE WAN may appear under its own key (the docs say to try the key shown in *Interfaces → Overview*).
- pfSense users get nothing from M19f while Q3 = A.
</content>
