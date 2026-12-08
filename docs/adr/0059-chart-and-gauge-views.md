# 0059 — The `gauge` and `chart` views, and history kept by the host

Status: accepted (design for M12d; the view part shipped with M12d, the history recorder with M12e).

## Context
ADR 0017 fixed a closed set of host-rendered views, each with a Go checker and a TS reader on shared cases; ADR 0024, 0031 and 0042 added views the same way. The next integrations need two shapes none of them has:

- **a round meter**: Unraid CPU and memory (M13b), Proxmox and Glances load (M14e), "blocked %" of Pi-hole and AdGuard Home (M14b);
- **a small history line**: Home Assistant sensor history (M13a), queries over time (M14b), speed tests (M14g).

Some services keep their own history and serve it: Home Assistant's [`GET /api/history/period/<timestamp>`](https://contributors.home-assistant.io/core/internals/rest-api/) returns the states of an entity with `last_changed` times; Pi-hole serves its activity graph through its [API](https://docs.pi-hole.net/api/). Others only give the current number (Unraid CPU load): to draw a line, somebody has to remember the earlier readings.

Constraints: values are fetched on demand with a TTL and nothing runs while nobody looks (ADR 0016, 0032); a value is at most 64 KiB; idle RAM < 50 MB; initial JS < 150 kB gzip, so no chart library; declarative plugins map one JSON answer onto a view with one level of arrays, whole numbers and texts (ADR 0022). Prior art: Glance and Homarr draw small SVG sparklines next to the last value rather than full charts with axes.

## Options

Shape of a chart with several series:

1. One plot with all the lines, a shared scale and a legend. Needs one colour per line (the themes have no palette, and colour alone is not accessible) and breaks when the units differ.
2. **One small line per series, stacked: label, last value, sparkline.** No legend, no colour coding, every series has its own scale and unit. *Chosen.*

What a gauge shows in the middle:

1. A ready-made text (`"13.1 GB"`). Simple, but written by the server in one locale.
2. **A number and a unit, formatted by the browser**, or the percentage when there is none. *Chosen.*

Where history comes from when the service has none:

1. Persist samples on disk. Survives restarts, but it is a storage format to keep compatible, and steady writes on SD cards.
2. A background sampler per chart card. No holes, but it breaks "an idle dashboard costs nothing" (ADR 0016).
3. Keep the points in the browser. No server memory, but every tab and device has a different chart and a reload empties it.
4. **A recorder in the host's memory, bounded, fed by the fetches that happen anyway.** *Chosen.*

## Decision

Two new views. Strings, times and strict decoding follow ADR 0017. Neither has links.

### `gauge` — round meters
```json
{ "items": [
  { "label": "CPU", "percent": 37 },
  { "labelKey": "memory", "percent": 82, "value": 13.1, "unit": "GB", "level": "warning" }
] }
```
- `items`: required, 0–8 kept (extra cut).
- `percent`: whole number 0–100, how full the ring is. Anything else makes the value `invalid_value` (as a bad `counts` value does).
- Exactly one of `label` (data text, ≤ 100) or `labelKey` (a key of the card's manifest texts), with the `counts` rules of ADR 0024: both → `invalid_value`; none, or a key the manifest does not have → the item is skipped.
- `value`: optional finite number, |value| ≤ 10^15, shown in the middle with `unit` (text ≤ 16). Not a number or out of range → `value` and `unit` dropped; a `unit` without a `value` is dropped. Without a value the middle shows the percentage.
- `level`: optional, the existing vocabulary `info | warning | error` (ADR 0024); anything else is dropped. The integration decides it: 90 % is bad for a disk and good for a battery, so the host never derives it from `percent`.

### `chart` — small history lines
```json
{ "series": [
  { "label": "Living room", "unit": "°C", "min": 15, "max": 30,
    "points": [ { "t": "2026-12-08T09:00:00Z", "v": 21.4 },
                { "t": "2026-12-08T09:10:00Z", "v": null },
                { "t": "2026-12-08T09:20:00Z", "v": 21.9 } ] }
] }
```
- `series`: required, 0–4 kept. Each: optional `label` (≤ 100) or `labelKey` (both → `invalid_value`; an unknown key is dropped, the series stays), optional `unit` (≤ 16), required `points`.
- `min`, `max`: optional fixed scale (0 and 100 for a percentage); both finite with `min < max`, else both dropped. Without them the scale is the data's own range.
- A point is `{t, v}`: `t` an RFC 3339 time, normalised to UTC whole seconds; `v` a finite number with |v| ≤ 10^15, or `null` for a hole (the sensor was unavailable, nobody was sampling). Points with a bad `t` or `v`, or a `t` not later than the previous kept point, are dropped. A `null` is kept only between two numbers.
- At most **150 points** per series; of a longer series the **newest** 150 are kept (150 covers a day in 10-minute steps). Integrations with denser history thin it themselves.
- There is no "last value" field: the UI takes the last number of `points`, so the two can never disagree.
- Size: the longest value (4 series × 150 points with 17-digit numbers and 100-character labels) is about 36 KiB, under the 64 KiB cap; a test pins it.

### `stat` and one-row cells
Unchanged: a card type of either view may set `stat: true` and fill `Value.Stat` (ADR 0017); the host derives nothing. In a one-row cell or list section the card shows its `stat` if it has one, otherwise the first gauge (label and percentage) or the first series (label, last value and unit).

### Rendering
Inline SVG drawn by Svelte from the checked numbers; no library, no `{@html}`, colours from theme tokens only, so light, dark and custom themes apply.
- **Gauge**: a wrapping grid (one row per item in a narrow card, like `counts`). Each meter is a `role="meter"` element with `aria-valuemin/max/now`, the label as its name and `aria-valuetext` saying the shown text plus the translated level for `warning` and `error`; the level also changes the ring's colour, never colour alone. The middle text uses `Intl.NumberFormat` in the UI locale (`37%` / `37 %`, `13.1 GB` / `13,1 GB`).
- **Chart**: one row per series: label (the card title when the only series has none), last value with at most 2 decimals and unit, and the line. The x axis is time, so uneven sampling is drawn truthfully; the line breaks at holes; with fewer than two numbers there is no line, only the value. The SVG is `aria-hidden`; a visually hidden sentence gives the last, lowest and highest value and since when ("since 2 hours ago").

### History kept by the host
An additive change to the integration contract (`ContractVersion` stays 1):

```go
// Record keeps v as the newest sample of the named series of the card being
// fetched and returns the series, oldest first, the new point last.
func (e Env) Record(series string, v float64) []ChartPoint
```
`Env` gains the func field `Recorder` behind it, set by the fetcher for card fetches only; where it is nil (connection tests, actions, image requests, an integration's own unit tests) `Record` returns just the new point. An integration with a current number calls `Record` in `Fetch` and puts the returned points in a `chart` series; one with an upstream history API ignores the recorder and maps the answer.

- **Key**: the card's cache key (ADR 0016: type, integration version, canonical options, connection and secret revision) plus the series name (`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`). Identical cards share one history; edited options, an updated integration or a re-saved secret start a new one. The integration never sees or picks the key.
- **Caps**: 150 points per series (a ring, the oldest dropped), 4 series per card, 200 series in total (≈ 480 KiB of samples at 16 bytes each). A fifth name for a card, or an invalid name, is not recorded: `Record` returns the single new point. When a new series would be the 201st, the series written longest ago is evicted.
- **Pruning**: series of cards no longer in the config go with their cache entry (`Retain`), so in practice memory is bounded by the cards on the dashboard.
- **Timing**: a sample is taken when a fetch runs, that is at most once per TTL and only while somebody is looking. A sample in the same second as the previous one replaces it. When a sample comes later than `max(3 × TTL, 2 min)` after the previous one (tab hidden, nobody looking, the upstream failing and backing off), a hole is stored between them, so the line is not drawn across time nobody measured.
- **Restart**: nothing is persisted; the chart starts again from one point.
- **Plugins** do not get the recorder. A plugin chart is built from points its upstream already has. A `record` mapping can be added later without a contract change if plugin authors ask for it.

### Plugin shapes (ADR 0022)
- `gauge`: array `items` (max 8) with `percent` (integer, required), `label`, `labelKey`, `value` (number), `unit`, `level`.
- `chart`: **one series**, mapped flat because the runtime has one level of arrays: fields `label`, `labelKey`, `unit`, `min`, `max` (numbers) and array `points` (max 150) with `t` (text, required; `"type": "time"` converts Unix time) and `v` (number, required). The runtime wraps it as `{"series": [ … ]}`. Unlike other arrays, `points` keeps the **last** `max` elements of the upstream array.
- A new field kind **number** (a JSON number or numeric text, finite, not rounded) joins *text*, *integer* and *date*.
- The install-time label rules of `counts` (never both `label` and `labelKey`; a constant key must be an `en` text) apply to both views.

## Consequences
- Two renderers and two Go/TS checker pairs with shared cases (`gauge-cases.json`, `chart-cases.json`); a few i18n texts; all UI code in the lazy integration-card chunk, so initial JS does not grow.
- Recorded charts have holes whenever nobody was looking and are empty after a restart. That is the price of "idle costs nothing"; integrations whose service has a history API should use it. The longest recorded window is 150 × the polling cadence (25 min at a 10 s TTL, 12.5 h at 5 min).
- Rotating a connection's secret or updating an integration empties its recorded charts (new cache key). Accepted: it is rare, and it keeps the recorder keyed exactly like the cache.
- Plugins can show several series only as several cards, and cannot mark holes (a point without `v` is skipped).
- Guests (ADR 0050): neither view has a `url`; labels pass through the existing `label` rewrite. No change to the redactor.
- No new outbound request, secret, remote resource or stored file: no security decision is open.
