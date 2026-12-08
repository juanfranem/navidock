# 0017 — Integration value contract, views and the stat (glance) variant

## Context
ADR 0010 moved the glance/stat card variant to M4 "together with the integration value contract". Integration cards need to show data the host can render safely and in both languages: AEMET gives a 7-day forecast with Spanish sky descriptions; feeds give items whose titles and descriptions may contain HTML. M8 plugins must be able to produce values without shipping frontend code (ADR 0014), and the host must not trust what an integration returns.

## Options
1. **Each card type ships its own component** and receives arbitrary JSON. Most flexible; impossible for M8 plugins without running their JS in our origin.
2. **A closed set of host-rendered views**, each with a fixed, validated data shape; a card type declares one view; any card may also return a `stat` summary that the `stat` variant shows. New views are added by the milestones that need them.
3. **One generic view** (key/value table or templating like Glance's custom-api). Flexible, but poor UX for forecasts or media and templates are a second language to secure.

## Decision
Option 2.

**Value** (Go `integration.Value`, ADR 0014): `{ "stat"?: Stat, "data": <view shape> }`. The host validates it against the card's `view` before caching (`invalid_value` otherwise). All strings are **plain text** (control characters other than `\n` removed, trimmed, truncated to the limit), rendered by Svelte as text — never `{@html}`. URLs are absolute `http`/`https` only (others dropped). Times are RFC 3339; the UI formats them with `Intl` in the user's locale. Numbers are metric.

**Stat** (shown by the `stat` variant; optional, only for card types with `stat: true`):
```json
{ "value": "24", "unit": "°C", "label": "Madrid", "condition": "partly-cloudy" }
```
`value` ≤ 16 chars, `unit` ≤ 8, `label` ≤ 100 (data, not UI text), `condition` optional (vocabulary below).

**Views in M4** (later milestones add e.g. `media`, `queue`, `calendar`, `entities`):
- `list` — `{ "items": [ { "title", "url"?, "source"?, "time"?, "summary"? } ] }`; ≤ 50 items, `title` 1–300, `source` ≤ 100, `summary` ≤ 500. Used by news.
- `forecast` — `{ "place", "issuedAt"?, "days": [ { "date": "YYYY-MM-DD", "condition", "min", "max", "precipProb"? } ] }`; 1–7 days, `place` ≤ 100, temperatures integer degrees (°C, or °F for cards that ask for it) in [-130, 140], `precipProb` integer 0–100. Used by AEMET.

**Condition vocabulary** (host-translated, host-drawn icons): `clear`, `partly-cloudy`, `cloudy`, `overcast`, `fog`, `drizzle`, `rain`, `showers`, `thunderstorm`, `snow`, `sleet`, `hail`, `windy`, `unknown`. Integrations map their upstream codes onto it (AEMET `estadoCielo` codes → this list), so the UI never shows upstream-language text it cannot translate, and a second weather provider reuses everything.

**Error codes** (`integration.Error.Code`, translated by the UI): `not_configured`, `upstream_unreachable`, `upstream_timeout`, `upstream_status` (with `status`), `upstream_unauthorized`, `upstream_rate_limited`, `invalid_response`, `blocked_address`, `invalid_value`, and from M4d `missing_secret`.

**Card variants (schema v7, ADR 0010 extended):**
- Integration cards accept `variant` `"compact"` (default: the full view) or `"stat"` (only if the card spec has `stat: true`). `"tile"` is link-only. Invalid combinations → `invalid_format` at `….variant`.
- Link cards keep `compact`/`tile`; `stat` on a link → `invalid_format`.
- In a list section (ADR 0010) integration cards render their `stat` summary as a single row when they have one, otherwise the first line of their view.
- `stat` rendering: large `value`+`unit`, condition icon if any, `label` below; while loading a skeleton, on error the translated error with the last value dimmed.

## Consequences
- The UI ships one `IntegrationCard` that dispatches on `view`, three small renderers (`list`, `forecast`, `stat`) and an inline-SVG icon set for 14 conditions; no remote images, no HTML injection path.
- M5–M7 must add views (with Go + TS validation and shared test cases) rather than per-integration components. That is a little more design per milestone, in exchange for plugins in M8 getting the same views for free.
- Feed summaries lose their formatting (HTML is reduced to text). Showing thumbnails or formatted content is a security decision (ADR 0019 Q5).
