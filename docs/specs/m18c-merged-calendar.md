# M18c — One calendar over iCal, *arr releases and Home Assistant calendars

Design: no new ADR. It is the shape of [ADR 0071](../adr/0071-merged-downloads-card.md) (a new built-in integration without a connection, one optional `connection` field per source, a shared exported `Read` per source, one warning row per failed source) on [ADR 0060](../adr/0060-cards-with-several-connections.md) unchanged, with [ADR 0063](../adr/0063-secret-addresses.md) (iCal address read by the host) for the iCal source. It depends on M18a and M12c.

## Goal
A user who already has an iCal connection, Sonarr/Radarr/Lidarr connections and/or a Home Assistant connection adds one **Agenda** card. It lists, soonest first, the events of every chosen source for the next days, each row saying where it comes from. When one source is down, the others are still shown.

## Shape chosen
Extending `calendar.events` was rejected: it already uses 5 of the 5 connection fields ADR 0060 allows per card (five iCal addresses), and adding \*arr and Home Assistant would need the cap raised to 9 and would change a card people already have. A new built-in `agenda` (package `internal/integration/agenda`, card `agenda.events`) takes one field per source: `calendar` (one iCal address), `sonarr`, `radarr`, `lidarr`, `homeassistant` = 5 fields. Users who want several iCal addresses keep `calendar.events` (and add a second Agenda card). The three sources export a `Read` and their own cards use it, so they do not change.

## Scope
- In:
  - `calendar.Read` (iCal events of one address connection), `arrupcoming.Read` (one app's releases), `homeassistant.Calendars` (new: `GET /api/calendars/<entity>?start&end`, per the official REST API docs, with a handcrafted fixture).
  - New built-in `agenda` with the card `agenda.events`, registered in `builtin.All()`.
  - Docs: integration page, catalog tile, cards gallery, menu, screenshot; en + es texts; one Playwright e2e.
- Out: several iCal addresses on one card, Home Assistant calendar discovery (entity ids are typed), recurring Home Assistant events beyond what HA expands itself, actions, covers.

## Acceptance criteria
- [ ] AC1 *(sources unchanged)*: `calendar.events` and `arr.upcoming` return exactly what they return today (existing tests unchanged and green); `calendar.Read` and `arrupcoming.Read` return the same events/rows they use.
- [ ] AC2 *(Home Assistant calendars)*: `homeassistant.Calendars` asks `/api/calendars/<entity>` with `start`/`end` (RFC 3339, UTC) for each entity, with the bearer token only on that connection's client, and maps `start.dateTime` (timed) and `start.date` (all-day, midnight in the card zone) onto events; a 404 or 5xx or broken JSON is an error with a code and no upstream text.
- [ ] AC3 *(manifest)*: `agenda` is in `builtin.All()`, valid, `Private`, no connection, category Info; one card `agenda.events` (`list`, `Stat: true`, TTL 10 min, 2×3) with the connection fields `calendar`, `sonarr`, `radarr`, `lidarr`, `homeassistant` (optional, in that order), `haCalendars` (list of `calendar.*` entity ids, up to 10), `days` (1–30, 7), `limit` (1–50, 10), `timeZone`. All keys exist in `en` and `es`. A card with no source is refused with `required` on the five fields; `homeassistant` without entities is refused with `required` on `haCalendars`; a bad entity id with `invalid_format`.
- [ ] AC4 *(merged value)*: with the four sources answering from fixtures through `integration.NewFetcher`, each gets only its own requests and credential, nothing goes to an empty field; rows are merged by time, cut to `limit`, and each row's `source` starts with the source's name; all-day events use `timeStyle: "day"`. The stat is the number of events in the window.
- [ ] AC5 *(one source down)*: a chosen source that answers 401, 500, broken JSON, times out or has no usable secret gives one `warning` row with a `titleKey` (`calendarKey|calendarDown|<app>Key|<app>Down|homeassistantKey|homeassistantDown`), before the events, not counted against `limit`; the card is an error (the first source's, in field order) only when every source fails.
- [ ] AC6 *(private, guests)*: for a guest `GET /api/values` answers `sign_in_required` for an `agenda.events` card without fetching, and the guest config drops its options.
- [ ] AC7 *(Playwright)*: against local fake iCal, Sonarr and Home Assistant servers, an Agenda card added through the UI shows rows of all three with their source names and its name in Spanish; after the fake Home Assistant answers 500 and the value is fetched again, the other rows remain with one translated warning row.

## Design notes
- Options: `{"calendar": "<id>", "sonarr": "<id>", "radarr": "<id>", "lidarr": "<id>", "homeassistant": "<id>", "haCalendars": ["calendar.family"], "days": 7, "limit": 10, "timeZone": ""}`.
- Rows: the `list` items of `calendar.events` (`title`, `source`, `time`, `timeStyle`, `level`, `titleKey`). iCal: `source` is the place; \*arr rows keep `arr.upcoming`'s `source` ("Sonarr · Show") and `url`; Home Assistant: `source` is "Home Assistant" plus the place. iCal rows put the connection name first as `calendar.events` does with several calendars. Sorting: `time`, then title.
- Fetch structure copies `arrupcoming`: one goroutine per source, `env.ClientFor(key)` for the HTTP sources, `env.ReadAddress` for iCal. Home Assistant: one request per entity (at most 10, 4 at a time).
- No config schema bump; contract stays version 1.

## Test strategy
Go table-driven, `httptest` only. Fixtures: iCal body and a Home Assistant `/api/calendars` answer under `internal/integration/agenda/testdata/` and `homeassistant/testdata/`, from the official docs with fictional names. The guest test copies `downloads_private_test.go`. Playwright copies `web/e2e/downloads.e2e.ts` (port 4671).

## Security considerations
- Nothing new in the model: secrets stay per connection and are injected by the host (ADR 0060, 0063); the iCal address is read only by the host. The card is private because `calendar` is (ADR 0061 Q3 = B): the strictest of the sources.
- Entity ids are validated (`^calendar\.[a-z0-9_]+$`) and path-escaped; no user text goes into other parts of a request. Errors never carry upstream messages. Built-ins only.
- Touches the `security-reviewer` trigger list (outbound request with injected secret to a new Home Assistant endpoint).

### Open security decisions
None.

## Risks / open questions
- One iCal address per Agenda card (field cap). Revisit if users ask: raising the cap is a one-line change.
- Home Assistant calendar entities are typed by the user, not discovered.
