# 0030 — How NaviDock reads Home Assistant

Status: accepted (architecture). Token storage and anything that changes Home Assistant (actions) are security questions in [ADR 0033](0033-m6-security-decisions.md); this ADR only covers reading states.

## Context
M6 adds Home Assistant (HA) cards: a list of entities (sensors, binary sensors, switches, lights…) shown like HA's own *entities* card, and later toggles (M6b). NaviDock fetches on demand with a TTL cache (ADR 0016), through the host client and secret injection (ADR 0018, 0023), and draws only host views (ADR 0017). A homelab HA instance can have thousands of entities, many with large attributes (weather forecasts, media players, `sensor.*` with long lists).

HA offers ([REST API](https://developers.home-assistant.io/docs/api/rest/), now at [contributors.home-assistant.io](https://contributors.home-assistant.io/core/internals/rest-api/); [WebSocket API](https://developers.home-assistant.io/docs/api/websocket/)):
- `Authorization: Bearer <token>` on every request; scripts use a **long-lived access token** created on the user's profile page (valid 10 years). There are no scoped tokens: a token can do whatever its HA user can.
- `GET /api/` → `{"message": "API running."}`; `GET /api/states` → every state object the user may read; `GET /api/states/<entity_id>` → one state object or `404`; `POST /api/services/<domain>/<service>`; `POST /api/template` renders a Jinja template.
- WebSocket `subscribe_entities` / `subscribe_events` push state changes.

Prior art: Homarr's HA integration stores one URL + token and offers an *Entity State* widget (one entity, optional toggle) and an *Execute Automation* widget ([Homarr HA integration](https://homarr.dev/docs/integrations/home-assistant/)); Glance has no built-in HA widget, users point its `custom-api` widget at `/api/states/…`.

## Options
1. **One `GET /api/states/<entity_id>` per configured entity**, bounded concurrency, per-entity 404 shown on its row. Cost grows with the entities on the card (≤ 20), not with the size of the HA instance.
2. **One `GET /api/states` and filter.** One request, but the body grows with the whole instance (several MB on large installs, more than the Pi budget likes per fetch) and has to be read entirely every TTL.
3. **WebSocket subscription** kept open by the server, pushing changes to the browser (SSE). Real-time, but a permanent background connection and goroutines per HA instance, a push channel to the browser that nothing else uses, and work even when nobody looks at the dashboard — against ADR 0016's "idle costs nothing".
4. **`POST /api/template`** with a template that renders only the needed fields. One small response, but the template is a second language to build and escape, and HA restricts template rendering to admin users, which would force an admin token.

## Decision
Option 1.
- Integration id `homeassistant`; one connection per HA instance: required `url` field (the HA base URL, path prefix kept for HA behind a sub-path), `urlField: "url"`, `insecureTls` allowed (self-signed LAN certificates, ADR 0019 Q6 = A), secret `{in: "header", name: "Authorization", prefix: "Bearer "}` injected by the host only to the bound origin (ADR 0023). The integration never sees the token.
- `Fetch` requests `{base}/api/states/{entity_id}` (entity id path-escaped, validated as `^[a-z0-9_]+\.[a-z0-9_]+$` at save time) for each entity of the card, **at most 4 at a time**, keeping the configured order; each body ≤ 256 KiB. A `404` makes that row `not_found`; `401`/`403` or any other non-2xx fails the card with the generic codes (ADR 0017), so one bad token does not produce 20 identical row errors.
- `TestConnection` is `GET {base}/api/` expecting `200` and `{"message":"API running."}`.
- HA's raw states are mapped by the integration onto the `entities` view's closed vocabularies (ADR 0031); the mapping table lives in the integration package so it can grow without touching the host.
- Freshness: TTL 15 s, possible because built-in integrations get a lower TTL floor (ADR 0032).

## Consequences
- Up to 20 small requests per card per TTL to a LAN service; with 5 HA cards and a 15 s TTL that is ≤ 7 requests/s while the dashboard is visible, nothing while hidden. Acceptable for HA; a "fetch all via `/api/states` when a card has many entities" optimisation can be added later without a contract change.
- No push: a toggled light appears changed after at most one TTL + one poll (≈ 15–30 s), or immediately after a NaviDock action (M6b refreshes the card's cache entry after a successful call).
- M6b's actions reuse the same connection, client and secret; only `POST /api/services/…` is added, under the rules [ADR 0033](0033-m6-security-decisions.md) settles.
- HA camera entities (`/api/camera_proxy/<entity_id>`) can later reuse the image route designed for Frigate (M6d), not this fetch path.
