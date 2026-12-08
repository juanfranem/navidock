# 0045 — Frigate events

Status: accepted (M6c). Security answers: [ADR 0033](0033-m6-security-decisions.md) Q4 = B, Q7 = B.

## Context
M6c shows Frigate's recent detections in a `list` card with a stat "events in the last 24 h". Frigate (0.14+) serves `GET /api/events` with filters `cameras`, `labels`, `after`, `limit` (default 100) and `include_thumbnails` (default 1: base64 JPEGs inside the JSON). Port 5000 needs no login; port 8971 needs a JWT (`Authorization: Bearer`). Labels are model class names ("person", "car") that users read in their language, but values are cached once for every viewer, so the server cannot translate them.

## Decision
1. **One request per fetch:** `GET /api/events?after=<now − 24 h>&include_thumbnails=0&limit=100` plus the card's `cameras`/`labels`. The list shows the newest `limit` (option, 1–20) of those events; the stat is the number returned, `"100+"` at the cap. One cheap request, no separate count endpoint (`/api/events/summary` groups by calendar day in a time zone, not a rolling 24 h). A quiet camera shows "No items" rather than old events: the card is "what happened today".
2. **TTL 60 s:** LAN service without quotas (ADR 0032); events are not by-the-second like HA states.
3. **Optional connection secret:** `SecretSpec.Optional`. Without a secret bound to the connection the host sends none (port 5000); with one it injects it as always. A secret saved for another address is never sent (unchanged rule) and the card then runs without it.
4. **`titleKey` on `list` items:** a key of the card's own manifest texts, like `counts` `labelKey` (ADR 0024); `title` stays required and is the fallback (unknown key → dropped by the checker). Frigate labels with a text: person, car, motorcycle, bicycle, bus, truck, boat, dog, cat, bird, horse, deer, bear, fox, raccoon, squirrel, rabbit, package, face, license_plate (keys `label.<name>`). Others are shown as Frigate sends them.
5. **Private integrations (Q7 = B):** `Manifest.Private`. `/api/values` answers their cards with `sign_in_required`, without fetching, to callers without write access (guests while login is on). "Signed-in user" is the write class of ADR 0012, so with login off everyone sees them, as with every other write-class feature (the M6d image route, actions in Q3 = A).
6. **No people's names, no images:** `sub_label` (face or plate recognition) is left out of the value; thumbnails are never requested.

## Consequences
- Frigate < 0.14 (singular `camera`/`label` parameters) ignores the filters; documented as unsupported.
- A busy install with more than 100 events a day shows "100+".
- `titleKey` is available to every integration's `list` cards; plugins can use it with their own texts.
