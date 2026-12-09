# 0031 — The `entities` view

Status: accepted.

## Context
ADR 0017 fixed a closed set of host-rendered views (`list`, `forecast`), validated in Go and TypeScript, and said later milestones add views such as `entities`. M6a needs HA-like rows: icon, name, state with unit, on/off for switch-like entities, "unavailable" and "not found" states. HA's REST states are raw and English-only (`"on"`, `"not_home"`, `"unavailable"`); HA's own frontend translates them per domain and device class. NaviDock's UI is `en` + `es` and must not show untranslatable upstream words where a translation is obvious. M6b will make some rows actionable; M8 plugins and M7 (container/VM state) may reuse the view.

## Options
1. **Generic `entities` view with closed vocabularies**: each row carries raw `state` text plus optional `stateKey` (host-translated vocabulary), `kind` (`sensor`/`binary`/`toggle`), `icon` (host-drawn vocabulary), `unit`. Integrations map upstream values onto the vocabularies, as AEMET maps sky codes onto conditions.
2. **Reuse `list`** with `title` = name and `summary` = state. No new view, but no icons, no on/off, no unit alignment and nothing M6b can attach an action to.
3. **HA-specific view** (`homeassistant` shape with `domain`, `attributes`). Closest to HA, but leaks one vendor's model into the host and plugins could not reuse it.

## Decision
Option 1. View name `entities`; `CardSpec.View` may be `"entities"`; `CheckValue` and the TS validator gain it with shared test cases (ADR 0015 pattern).

```json
{ "items": [
  { "id": "binary_sensor.front_door", "name": "Front door", "status": "ok", "kind": "binary",
    "on": false, "stateKey": "closed", "icon": "door", "changedAt": "2026-12-07T09:12:00Z" },
  { "id": "sensor.living_temperature", "name": "Living room", "status": "ok", "kind": "sensor",
    "state": "21.5", "unit": "°C", "icon": "temperature" },
  { "id": "light.kitchen", "name": "Kitchen", "status": "unavailable", "kind": "toggle", "icon": "light" },
  { "id": "sensor.gone", "name": "sensor.gone", "status": "not_found", "kind": "sensor", "icon": "generic" }
] }
```

Rules (Go `CheckValue` and TS validator):
- `items`: 1–50 rows (the HA card allows 20). Unknown keys refused (strict decoding, as other views).
- `id` 1–255 plain text (opaque to the UI; M6b sends it back with an action). `name` 1–100 (data, not UI text).
- `status` ∈ `ok`, `unavailable`, `not_found`. When not `ok`, `state`, `stateKey`, `unit` and `on` are dropped.
- `kind` ∈ `sensor`, `binary`, `toggle`. `on` (boolean) only for `binary`/`toggle`, dropped otherwise.
- `state` ≤ 64 plain text; `unit` ≤ 16; `stateKey` from: `on`, `off`, `open`, `closed`, `opening`, `closing`, `detected`, `clear`, `wet`, `dry`, `connected`, `disconnected`, `low`, `normal`, `problem`, `ok`, `locked`, `unlocked`, `jammed`, `home`, `away`, `unknown` — anything else dropped (the UI then shows `state`). A row with neither `state` nor `stateKey` while `ok` shows "—".
- `icon` from: `generic`, `temperature`, `humidity`, `power`, `battery`, `door`, `window`, `motion`, `light`, `switch`, `lock`, `person`, `fan`, `cover`, `camera` (added by ADR 0068); anything else becomes `generic`. 15 inline SVGs like the condition icons (ADR 0017).
- `changedAt` RFC 3339, normalised to UTC; invalid dropped.

Rendering: one row per item — icon, name, then the value right-aligned: the translated `stateKey` if any, else `state` (formatted with `Intl.NumberFormat` in the user's locale when it is a finite number, at most 2 decimals) followed by `unit`; `binary`/`toggle` rows also show an on/off pill (read-only until M6b); `unavailable` rows dimmed with the translated "Unavailable"; `not_found` rows show "Entity not found" with the id. In a list section (ADR 0010) the card shows its `stat` or, without one, the first row.

## Consequences
- Integrations own the upstream → vocabulary mapping (HA's domain/device-class table lives in `internal/integration/homeassistant`); the host only ever draws known icons and translated words.
- Adding a state word or an icon is an additive host change (Go list, TS list, `en`/`es` texts, SVG), no contract bump.
- M6b adds actions by letting a `toggle` row be clicked; the view shape does not change (the server decides which rows are actionable from the card's configuration, never from the value).
