# 0068 — Additive fields for the `entities` and `gauge` views (M13)

Status: accepted (design for M13a2, M13b1, M13d2).

## Context
Three M13 cards need a little more than today's views carry:
- **Home Assistant climate** (M13a2): a thermostat has a measured temperature, a target temperature and what it is doing (heating, idle…). An `entities` row shows one value: the translated `stateKey`, else `state` + `unit` (ADR 0031).
- **Home Assistant covers** (M13a2): `open` plus a position from 0 (closed) to 100 (fully open).
- **Unraid system** (M13b1): CPU and memory meters plus the server's uptime; Proxmox and Glances (M14e) need the same. A `gauge` has no place for a time (ADR 0059).
- **Frigate stats** (M13d2): camera rows in `entities` want a camera icon.

ADR 0031 says new state words and icons are additive host changes; new fields need a decision.

## Options
1. **Free text** (`"21.5 → 22 °C, heating"` in `state`). No host change, but numbers formatted by the server in one locale and English words: against ADR 0031 and ADR 0059.
2. **New views** (`climate`, `uptime`). Exact fit, two more renderers and checker pairs for one row type and one line of text.
3. **Optional typed fields on the existing views, closed vocabularies, formatted by the browser.** *Chosen.*

## Decision
`entities` rows gain three optional fields, kept only on `ok` rows (dropped otherwise, like `state`):
- `target`: finite number, |v| ≤ 10^15, shown after the value as "→ 22 °C" (same `unit`, `Intl.NumberFormat`, ≤ 2 decimals) with a visually hidden "target" / "objetivo".
- `activity`: one of `heating`, `cooling`, `idle`, `drying`, `fan`, `preheating`, `defrosting`, `off`; anything else dropped. Shown as a small translated label next to the value.
- `position`: whole number 0–100; anything else dropped. Shown after the value as "· 40 %" (`Intl.NumberFormat` percent).
- Icons gain `thermostat` and `camera` (inline SVGs, as the others).
- The value cell rule becomes: translated `stateKey`, else `state` + `unit`; then `target`, `position` and `activity` when present. With neither `state` nor `stateKey` but a `target` the value shows "—" then the target.

`gauge` data gains one optional top-level field:
- `upSince`: an RFC 3339 time (normalised to UTC whole seconds like chart points), not in the future by more than 5 minutes, else dropped. Shown under the meters as "Up for 12 days" / "Encendido desde hace 12 días" (the duration with `Intl.NumberFormat` `style: 'unit'`, `unitDisplay: 'long'`, in the largest whole unit of days, hours or minutes), with the exact boot time in a `title`.

Rules apply in the Go checkers and the TS readers with shared cases (`entities-cases.json`, `gauge-cases.json`). Strict decoding stays: the new keys are added to the Go structs. Plugin mappings (ADR 0022) do not get the new fields until a plugin author asks.

## Consequences
- One renderer change each in `EntitiesView` and `GaugeView`; about 14 new `en`/`es` texts; two SVG icons. All in the lazy integration-card chunk, initial JS unchanged.
- The one-row (compact) form of both views is unchanged.
- No new request, secret or remote resource.
