# 0024 — Media views: `progress`, `counts`, list item `level`, stat label fallback

Status: accepted. Extends [ADR 0017](0017-integration-values-and-stat-variant.md); each part ships with the first sub-milestone that uses it (see the M5 section of the roadmap).

## Context
M5 adds Jellyfin (latest, now playing, libraries) and the \*arr apps (queue, calendar, health). ADR 0017 fixed a closed set of host-rendered views (`list`, `forecast`, plus the `stat` summary) and said later milestones add views "rather than per-integration components", so M8 plugins get them too (ADR 0022 maps onto the same shapes). What M5 needs to show:

| Card | Data | Fits `list`? |
|---|---|---|
| Jellyfin latest | title, series/year, date added, link | yes |
| \*arr calendar | title, episode, air time (future), link | yes: `relativeTime` already says "in 2 days" |
| \*arr / Prowlarr / Bazarr health | message, source, severity (notice/warning/error) | almost: no severity |
| Jellyfin now playing, \*arr queue | title, who/where, progress %, paused/downloading/failed, time left | no |
| Jellyfin libraries, Prowlarr indexers, Bazarr wanted | a few named numbers | no |

M6 (Home Assistant sensors) and M7 (Unraid disks, containers) will need the same two missing shapes: "things in progress" and "named numbers".

## Options
1. **Reuse `list` for everything**, packing progress and counts into `source`/`summary` text. No new UI, but numbers are not localised, there is no progress bar, and severity is invisible.
2. **One view per card type** (`nowPlaying`, `queue`, `calendar`, `health`, `libraries`…). Best fit per card, but five or more renderers and plugin shapes, most of them near-duplicates.
3. **Two generic views plus one optional list field**: `progress` (items with a percentage and a state) for now playing and queues, `counts` (labelled integers) for libraries and similar, and an optional `level` on `list` items for health; calendar and latest stay on `list`. *Chosen.*

## Decision
Option 3. All strings follow ADR 0017 (plain text, cleaned and cut by `CheckValue`, never `{@html}`; links `http`/`https` without userinfo; times RFC 3339, formatted by the browser).

**`list` items gain an optional `level`**: `"info" | "warning" | "error"`; any other value is dropped (the item is kept). The UI draws a small coloured marker before the title with a translated, screen-reader-only label (`integration.level.*`). Health checks map \*arr `notice` → `info`; `ok` results are not listed. Additive: existing list values are unchanged.

**`progress`** — things that are under way:
```json
{ "items": [ { "title": "The Expanse · S02E05", "subtitle": "Living room TV",
               "summary": "Import pending", "url": "https://…", "progress": 42,
               "state": "active", "eta": "2026-12-07T21:30:00Z" } ] }
```
- 0–50 items; `title` 1–300 (items without one are skipped), `subtitle` ≤ 300, `summary` ≤ 500 (tooltip, like `list`), `url` as `list`.
- `progress` optional integer 0–100 (out of range or not an integer → dropped).
- `state` optional, host-translated vocabulary `active | paused | queued | warning | error | done` (unknown → dropped). Integrations map onto it: Jellyfin playing → `active`, paused → `paused`; \*arr `downloading` → `active`, `paused` → `paused`, `queued`/`delay` → `queued`, tracked-download `warning` → `warning`, `failed`/tracked `error` → `error`, `completed`/`importPending` → `done`.
- `eta` optional RFC 3339 time (when it ends or finishes), shown relative ("in 23 min").
- UI: one row per item — state icon (inline SVG, translated `aria-label`), title (link if `url`), muted subtitle, a native `<progress max="100">` when `progress` is present, relative `eta`. One-row cells show the first item's title and percentage.

**`counts`** — a few named numbers:
```json
{ "items": [ { "label": "Películas", "value": 1234 }, { "labelKey": "wanted.episodes", "value": 17, "url": "https://…" } ] }
```
- 0–20 items; `value` integer 0 – 2^53−1 (else the item is invalid → `invalid_value`); exactly one of `label` (data text, ≤ 100, e.g. a library name the user chose) or `labelKey` (a key of the card's own integration manifest `i18n`, for fixed labels such as Bazarr's "Episodes"; the host drops an item whose key is not in the manifest's `en` texts); optional `url`.
- UI: a wrapping grid of large numbers formatted with `Intl.NumberFormat` in the user's locale, label below; `labelKey` resolved with `integrationText` (the same lookup as card names).

**Stat label fallback.** When a `stat` has no `label`, the `stat` variant shows the card type's translated name instead (e.g. "Now playing", "Sonarr queue"). Integrations whose summary is a count leave `label` empty rather than putting untranslatable words in it. Applies to plugins too.

**Same contract on both sides.** Each view's Go check (`integration.CheckValue`) and TS reader (`web/src/lib/integrations/views.ts`) share test cases, as for `list`/`forecast`; the plugin runtime (`internal/plugin/mapping.go`) gains the `progress` and `counts` shapes and the `level` field in the same sub-milestone that adds them, so plugins can produce them (`labelKey` from a plugin refers to the plugin manifest's `i18n`). `Manifest.View` accepts the new names once they exist.

## Consequences
- Two new renderers (~100 lines of Svelte each, no dependency) and an icon set of six states; no remote images (artwork: [#60](https://github.com/juanfranem/navidock/issues/60) M5-Q1 = A, none for now).
- Calendar has no day grouping: items are sorted by time and read "in 2 days · S02E05". A grouped `agenda` view can be added later if users ask; the data would not change.
- `counts` labels are either user data or manifest keys, so the UI never shows upstream English words it cannot translate, and nothing in a value carries a translation of its own.
- M6/M7 should map sensors, disks and containers onto these views first and add a new view only when neither fits.
