# M13b1 — Unraid: system meters, load history and shares

Part 1 of M13b (split: M13b1 this, M13b2 UPS and notifications). Design: [ADR 0041](../adr/0041-unraid-graphql-api.md) (GraphQL, constant queries), [ADR 0059](../adr/0059-chart-and-gauge-views.md) (`gauge`, `chart`, `Env.Record`), [ADR 0066](../adr/0066-missing-permission-error.md) (`missing_permission`, new), [ADR 0068](../adr/0068-m13-view-additions.md) (`gauge.upSince`, new), [ADR 0042](../adr/0042-status-view.md). Security answer relied on: [ADR 0061](../adr/0061-m11-m14-security-decisions.md) Q7 = A.

## Goal
A user adds three more Unraid cards: CPU and memory meters with the uptime, a CPU and memory history line kept by NaviDock, and the user shares with their used space. When the API key lacks a permission, every Unraid card names the missing one.

## Scope
- In:
  - Host: `missing_permission` with a permission name (ADR 0066): Go error and `ErrorInfo`, TS error reader, `en`/`es` texts.
  - Host: `gauge.upSince` (ADR 0068): Go checker, TS reader, shared cases, `GaugeView` line.
  - Unraid: `unraid.system` (`gauge`), `unraid.load` (`chart` with `Env.Record`), `unraid.shares` (`status`); `FORBIDDEN` → `missing_permission` for all Unraid cards; integration version `1.1.0`; key help text and docs listing the wider permissions.
- Out (explicitly deferred): UPS and notifications (M13b2); per-core CPU, temperatures, network metrics; share settings (allocation, cache use); GraphQL subscriptions (NaviDock polls, ADR 0016); telling disk shares apart from user shares.

## Acceptance criteria
- [x] AC1 — `missing_permission` (ADR 0066): `integration.CodeMissingPermission`, `Error.Permission`, `ErrorInfo.Permission` (`json:"permission,omitempty"`), kept only if it matches `^[A-Za-z][A-Za-z0-9_.:-]{0,63}$` and only for that code; errors cached/backed off like `upstream_unauthorized`. UI: `integration.error.missing_permission` with `{permission}` in `<code>`, and the no-name text, in `en`/`es`; Vitest for the reader, Go test for the fetcher copy and the name check.
- [x] AC2 — Unraid permission errors: a GraphQL error with `extensions.code` `FORBIDDEN` (or message "Forbidden resource") and `path[0]` in the table below, with no usable data, gives `missing_permission` naming that permission; `FORBIDDEN` with an unknown or missing path gives `missing_permission` with the card's own permission (the first one of its query); `UNAUTHENTICATED` stays `upstream_unauthorized`. Applies to `unraid.array`, `unraid.docker`, `unraid.vms` too (existing `errors-forbidden.json` and `docker-forbidden.json` tests change their expected code to `missing_permission` with `ARRAY:READ_ANY` / `DOCKER:READ_ANY`); container/VM mutations (actions) keep their current error mapping.
- [x] AC3 — `gauge.upSince` (ADR 0068): Go and TS keep an RFC 3339 time normalised to UTC whole seconds, not more than 5 minutes in the future, else drop it; shared cases in `gauge-cases.json`. `GaugeView` shows "Up for {duration}" / "Encendido desde hace {duration}" with the largest whole unit (days, hours, minutes) through `Intl.NumberFormat` unit style, and the boot time in a `title`.
- [x] AC4 — `unraid.system`: fields `connection` (required); view `gauge`; no stat; TTL 15 s; size 2×3 (the uptime line does not fit under the meters in 2×2: a 2×2 card clipped the meter labels). Query (constant) `query { metrics { cpu { percentTotal } memory { total available percentTotal } } info { os { uptime } } }`. Items: `{labelKey: "cpu", percent: round(cpu.percentTotal)}` and `{labelKey: "memory", percent: round(memory.percentTotal), value: (total − available) / 1e9 rounded to 1 decimal, unit: "GB"}`; percents clamped to 0–100; level `warning` at ≥ 80 (CPU) / ≥ 85 (memory), `error` at ≥ 95 (both). `upSince` = `info.os.uptime` (Unraid sends the boot time as an ISO string). Missing `metrics.cpu` or `metrics.memory` leaves that item out; both missing → `invalid_response`.
- [x] AC5 — `unraid.load`: fields `connection` (required); view `chart`; `Stat: true`; TTL 60 s; size 2×2. Query `query { metrics { cpu { percentTotal } memory { percentTotal } } }`. Series `cpu` (`labelKey: "cpu"`, unit `%`, min 0, max 100, points `env.Record("cpu", v)`) and `memory` (same with `Record("memory", v)`), `v` rounded to 1 decimal. Stat: last CPU value, unit `%`, no label. With the fetcher's injected clock, three fetches 60 s apart give three points per series; with `Env.Recorder` nil one point each.
- [x] AC6 — `unraid.shares`: fields `connection` (required); view `status`; `Private: true`; `Stat: true`; TTL 5 min; size 2×3. Query `query { shares { name free used size } }`. One item per share with a non-empty name (≤ 100), sorted by name case-insensitively, at most 50: `state: "ok"`, `usage: {used: used × 1024, total: (used + free) × 1024}` when `used + free > 0` (KB → bytes; numbers as JSON numbers or strings, as `parse.go` reads disk sizes), no usage otherwise. No `summary`. Stat: number of shares (all of them, even when the list is cut to 50). `shares: []` → empty list.
- [x] AC7 — Manifest texts and docs: new labels/help in `en`/`es` (`system`, `systemHelp`, `load`, `loadHelp`, `shares`, `sharesHelp`, `cpu`, `memory`); `keyHelp` lists which extra permission each new card needs; `docs/user/integrations/unraid.md` gets the three card sections, a "Key permissions" table (card → permission, marking `INFO:READ_ANY` and `SHARE:READ_ANY`), a note that the load history lives in memory (holes while nobody looks, empty after a restart; ADR 0059), options and refresh tables, "What guests see"; `cards.md` entries; gallery fixtures and `docs/images/cards/unraid.system.png`, `unraid.load.png`, `unraid.shares.png`; Playwright with a fake Unraid shows the three cards and the `missing_permission` text for a forbidden `shares` query; `make docs-validate` passes; initial JS gzip size reported.

## Design notes
- Root field → permission (from `@UsePermissions` in the [Unraid API source](https://github.com/unraid/api), `api/src/unraid-api/graph/…`):

  | Root field | Permission | Used by |
  |---|---|---|
  | `array` | `ARRAY:READ_ANY` | `unraid.array` |
  | `info`, `metrics` | `INFO:READ_ANY` | all (hostname), `unraid.system`, `unraid.load` |
  | `docker` | `DOCKER:READ_ANY` | `unraid.docker` |
  | `vms` | `VMS:READ_ANY` | `unraid.vms` |
  | `shares` | `SHARE:READ_ANY` | `unraid.shares` |
  | `upsDevices` | `CONFIG:READ_ANY` | `unraid.ups` (M13b2) |
  | `notifications` | `NOTIFICATIONS:READ_ANY` | `unraid.notifications` (M13b2) |

  Keep it as one Go map in `unraid.go`; M13b2 uses the last two rows.
- Schema facts used (from [`generated-schema.graphql`](https://github.com/unraid/api/blob/main/api/generated-schema.graphql) and the resolvers): `Query.metrics: Metrics!` with `cpu: CpuUtilization { percentTotal: Float! }` and `memory: MemoryUtilization { total: BigInt!, used: BigInt!, available: BigInt!, percentTotal: Float! }`; `memory.service.ts` computes `percentTotal = (total − available) / total × 100` from `systeminformation.mem()` (bytes), hence `value = total − available`. `InfoOs.uptime: String` is documented "Boot time ISO string" and set to `bootTimestamp.toISOString()`. `Query.shares: [Share!]!` with `name`, `free`, `used`, `size` (BigInt, "(KB)"), `cache`, `comment`; the resolver returns user shares then disk shares.
- Unraid serves CPU utilisation from a 1 s poll and memory from a 2 s poll; a 15 s card TTL costs one cheap query per 15 s while somebody looks.
- `unraid.load` records only while a board with the card is open, so the line has holes; at a 60 s TTL the longest window is 150 min (ADR 0059). Both say so in the docs.
- Files: `internal/integration/unraid/system.go` (system, load), `shares.go`, `errors.go` (permission table, `keyRefused` → returns `missing_permission` for `FORBIDDEN`); host: `internal/integration/value.go` (code), `fetcher.go` (copy), `gauge_chart.go` (`upSince`), `web/src/lib/integrations/views.ts` (`readGauge`, error codes), `GaugeView.svelte`, `IntegrationCard.svelte` (error params).
- An older Unraid API without `metrics` answers a GraphQL validation error (no `FORBIDDEN`): `invalid_response` as today; the docs say which Unraid version is needed (see Risks).

## Security considerations
ADR 0061 answer relied on, repeated here:
- **Q7 = A — Unraid system info, shares, UPS, notifications: "Yes, read-only, with the wider read permissions listed in the docs. A card whose permission is missing says which one. Notification texts are for signed-in users only."** Read-only: only constant `query` documents are sent (no new mutation, no variables, no user text). Wider permissions listed: `INFO:READ_ANY` (already in the recommended key) and `SHARE:READ_ANY` (new), each tied to its card in the docs table and in the key help; NaviDock still accepts any key and does not check its rights. Missing permission named: AC1–AC2 (ADR 0066), names come from the constant table, never from upstream text. Notification texts: not in this part (M13b2).
- Access class: `unraid.system` and `unraid.load` are public, like `unraid.array`. `unraid.shares` is a private card type (`Private: true`, ADR 0065): share names are not for guests, who get `sign_in_required` and no request is made for them. Guests never see the connection's address or key (ADR 0049/0050).
- Memory: the load history is bounded by ADR 0059's recorder caps. No new outbound host or secret.
- Nothing open. Needs the security review (new key permissions, error contract).

## Test strategy
- Handcrafted fixtures in `internal/integration/unraid/testdata/`, shaped by the published schema: `system.json` (cpu 37.2, memory total 34359738368 / available 8589934592 / percentTotal 75, uptime `2026-11-27T08:00:00.000Z`), `system-strings.json` (BigInt as strings), `system-no-metrics.json` (`metrics: null` + FORBIDDEN path `["metrics"]`), `load.json`, `shares.json` (three shares, unsorted, one with `used`/`free` 0, sizes as strings and numbers), `shares-forbidden.json` (`path: ["shares"]`), `errors-unauthenticated.json` (existing), `errors-validation.json` (`Cannot query field "metrics"`, code `GRAPHQL_VALIDATION_FAILED`).
- Go table tests through `httptest`, asserting the exact constant query sent and the `x-api-key` header injected by the host. Recorder tests through the `Fetcher` with an injected clock (as M12e). Shared gauge cases for Go and Vitest. Playwright with a fake Unraid in the e2e file.

## Risks / open questions
- Unconfirmed: the oldest Unraid release whose bundled API has `metrics` and the `SHARE` permission on `shares` (both are on the API's `main` branch today). The docs will say "Unraid 7.2 or later with a current Unraid API (update the Unraid Connect plugin on older releases)"; an older API shows `invalid_response`.
- Unconfirmed: whether a `FORBIDDEN` on a nested field (e.g. `array.disks` needing `DISK:READ_ANY`) reports `path[0] = "array"`; the card then names `ARRAY:READ_ANY`, which is close but not exact. Acceptable.
- Disk shares (`disk1`, `cache`) appear next to user shares because the schema does not tell them apart.
- No open security question.
