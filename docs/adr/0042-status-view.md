# 0042 — The `status` view (rows with a state, usage and temperature)

Status: accepted (built in M7b).

## Context
ADR 0017 fixed a closed set of host-rendered views, added by the milestones that need them, with Go + TS validation on shared cases. Unraid (ADR 0041) shows rows of things with a state: the array and its disks (state, space used, temperature), Docker containers (running/paused/stopped, optional web UI link), VMs (running/paused/shut off). Neither `list` (title/summary text) nor `forecast` fits. Upstream state words ("DISK_DSBL", "EXITED", "SHUTOFF") cannot be shown as they are: the UI must translate them, as it does with weather conditions. Other likely users: *arr disk space and health (M5), future server integrations (Proxmox, TrueNAS) and plugins (ADR 0022).

## Options
1. **Generic key/value rows with free text** (`label`, `value` strings). Flexible, but upstream words reach the UI untranslated, numbers are formatted by the server in one locale.
2. **A `status` view with a closed state vocabulary and typed numbers** that the UI translates, colours and formats with `Intl`. *Chosen.*
3. **One view per Unraid card** (`array`, `containers`, `vms`). Exact fit, three renderers, nothing reusable.

## Decision
Option 2. Value data:
```json
{
  "summary": { "name": "Array", "state": "ok", "usage": { "used": 7600000000000, "total": 12000000000000 } },
  "items": [
    { "name": "disk1", "state": "ok", "usage": { "used": 3100000000000, "total": 4000000000000 }, "temp": 34 },
    { "name": "plex", "state": "running", "url": "http://192.168.1.10:32400/web" }
  ]
}
```
- `items`: 0–50 rows (an empty list is valid: "no containers"). `summary`: optional, one row with the same shape shown as the card header.
- `name`: plain text, 1–100 characters (data, not UI text). Rows without a name are dropped.
- `state`: one of `ok`, `running`, `paused`, `stopped`, `warning`, `error`, `unknown`; anything else becomes `unknown`. The UI shows a translated label and a coloured dot (green: ok/running; grey: stopped; amber: paused/warning; red: error; neutral: unknown), never colour alone.
- `usage`: optional `{ used, total }` whole bytes, `0 ≤ used ≤ total`, `total > 0`, both ≤ 2^53; otherwise dropped. The UI draws a bar and "7.6 / 12 TB" with `Intl.NumberFormat` (decimal units, as Unraid shows them).
- `temp`: optional whole °C in [-40, 150]; otherwise dropped.
- `url`: optional absolute http/https link without userinfo (same rule as `list`).
- `stat` stays the ADR 0017 summary (e.g. array used %, "12/15" containers running).
- In a list section the card shows its `stat` if it has one, otherwise the `summary` row, otherwise the first item.

## Consequences
- One Svelte renderer (`StatusView`) and one Go/TS checker pair with shared cases in `internal/integration/testdata/`; i18n gains 7 state labels.
- The registry's built-in view list gains `status`. Declarative plugins (ADR 0022) keep their own per-view mapping table; `status` is not offered to plugins until a mapping for it is added (plugin manifests declaring it stay refused with `unsupported_view`).
- New domains with different needs (media posters, calendars, entities) still get their own views; `status` is not a catch-all.
