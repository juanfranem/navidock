# M19e2 — New integrations: Scrutiny & What's Up Docker

## Goal
The user adds a connection to their Scrutiny (disk SMART monitoring) and/or their What's Up Docker (WUD) server and puts read-only cards on a board: which disks are healthy and how warm they are, which containers have a newer image tag.

## Scope
- In: integration `scrutiny` (category `monitoring`, no key) with connection + Test and card `scrutiny.disks` (`status`, private); integration `wud` (category `server`, optional HTTP Basic) with connection + Test and card `wud.updates` (`list` + stat, private). Docs pages, catalog tiles, gallery entries with screenshots, nav, README row, e2e flow, en + es texts.
- Out (deferred): any action (trigger a Scrutiny scan, update a container in WUD), SMART attribute detail, temperature history, WUD triggers/registries.

## Upstream API
Sources: Scrutiny README and its web API (`/api/summary`, the endpoint the dashboard uses; no auth by default) and the WUD documentation ("Authentication", the REST API behind its UI, `/api/containers`). Fixtures are handcrafted from those shapes with fictional disks and containers; no real responses.

| Service | Use | Request | Fields read |
|---|---|---|---|
| Scrutiny | Test, disks | `GET /api/summary` | `success`; `data.summary` keyed by WWN: `device.device_name`, `device.model_name`, `device.label`, `device.device_status` (0 passed; bit 1 = SMART failed, bit 2 = Scrutiny threshold failed), `smart.temp` |
| WUD | Test, updates | `GET /api/containers` | per container: `name`, `displayName`, `updateAvailable`, `image.name`, `image.tag.value`, `result.tag` |

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `scrutiny.disks` | `status` | `connection` | 5 min | 2×3 | no (private card) |
| `wud.updates` | `list` + stat | `connection` | 10 min | 2×3 | no (private card) |

Privacy decision (ADR 0065): both cards are private. Disk models, device names and health describe the user's hardware; container names and which of them run outdated versions describe what the server runs and where it is vulnerable. `glances.disks` is private for similar reasons.

## Acceptance criteria
- [x] AC1: `scrutiny` manifest valid and in `builtin.All()`, category `monitoring`: URL connection with `InsecureTLS`, no secret; `scrutiny.disks` is `status`, private, TTL 5 min; every text in en and es. Test calls `GET /api/summary` (`success` true and a `summary` object, else `invalid_response`).
- [x] AC2: `scrutiny.disks` returns one status row per disk: `ok` when `device_status` is 0, `warning` when only Scrutiny's thresholds failed (bit 2), `error` when SMART failed (bit 1, alone or with bit 2); `temp` from `smart.temp` when in range; name is the label, else model, with the device name; failing first, then by name, cut at 50; untrusted text plain and capped; passes `CheckValue`.
- [x] AC3: `wud` manifest valid and in `builtin.All()`, category `server`: URL connection with `InsecureTLS`, user name field and an optional Basic secret; `wud.updates` is `list` with a stat, private, TTL 10 min; en and es texts. Test calls `GET /api/containers` (a JSON array, else `invalid_response`). With a secret through `integration.NewFetcher` the Basic header reaches only the connection's origin; without one, none is sent and the fetch works.
- [x] AC4: `wud.updates` lists the containers with `updateAvailable` true: title the container name, source `current → new` tag (`image.tag.value` → `result.tag`; the list view shows the source line), summary the image name (tooltip); sorted by name, cut at 50; the stat is the total count; text plain and capped; passes `CheckValue`.
- [x] AC5: Errors for both: `401`/`403`, `404`, `5xx` map through `StatusError`; a body that is not JSON of the right shape or is over 1 MiB is `invalid_response`; unusable options or address give `not_configured`.
- [x] AC6: Docs: `docs/user/integrations/scrutiny.md` and `wud.md` with the standard header, catalog tiles, gallery entries with screenshots, nav and README rows; category test updated; docs tests and the strict docs build pass.
- [x] AC7: Playwright against local fake Scrutiny and WUD servers: add each connection and card, see the rows; the WUD password is not in `/api/config`.

## Design notes
- Own packages `internal/integration/scrutiny` and `internal/integration/wud`, copying the small helpers of Jackett (base URL, error helpers) to keep packages independent.
- WUD's Basic mode is `SecretInBasic` with `UserField: "username"`, `Optional: true`, as Glances and Transmission (ADR 0062); the integration never sees the password.
- No upstream URL is ever followed or shown: WUD's `result.link` is ignored.

## Security considerations
Nothing new is open: the existing Basic mode is reused, both cards are signed-in only, both services are read with one `GET`, text from upstream is cleaned and capped.

## Risks / open questions
- Both APIs are the ones behind each web UI, not formally versioned. Missing fields are tolerated where they only enrich a row (temperature, source), and are `invalid_response` where the shape is gone.
- WUD with several local watchers may repeat a container name; rows are not deduplicated.
