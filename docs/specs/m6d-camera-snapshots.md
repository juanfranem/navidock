# M6d — Home: camera snapshots

Design: [ADR 0047](../adr/0047-card-images.md) (image contract, route, cache, `image` view, card image references). Security answers used: [ADR 0033](../adr/0033-m6-security-decisions.md) Q5 = A (same-origin image route per saved card, no CSP change), Q6 = A (JPEG/PNG/WebP by magic bytes, ≤ 2 MiB, ≤ 2 fetches at once, short shared cache), Q7 = B (cameras need a signed-in user). Builds on M6c ([ADR 0045](../adr/0045-frigate-events.md)).

## Goal
A signed-in user (everyone while login is off) adds a "Frigate camera" card and sees the latest snapshot of one camera, refreshed every 10 seconds; the "Frigate events" list shows a small thumbnail per event. Images are fetched by NaviDock and served from its own origin; guests never get them and Frigate never sees a request on their behalf.

## Scope
- In: `integration.Imager` (built-ins only) and `Registry.Imager`; `Fetcher.Last` and `Fetcher.Image` (checks, limits, cache); route `GET /api/cards/{cardId}/image?target=…`; new `image` view (Go check + TS reader + `ImageView`); card image references on `list` items (`card-image:<target>`, Go + TS + shared cases); `frigate.camera` card and event thumbnails on `frigate.events` (`frigate` 1.1.0); i18n `en`/`es`; README; Playwright.
- Out: Home Assistant `camera.*` entities (deferred: needs an `Imager` on `homeassistant`, a camera card type and HA's `camera_proxy` endpoint; the route and contract already allow it); live view (M6e); event snapshots/clips (`snapshot.jpg`, recordings); image re-encoding (Q6 option C); links to Frigate's UI.

## Acceptance criteria
- [x] AC1 — Contract: `integration.Imager` with `ImageTargets(card, last *Value) []string` and `ImageURL(card, target) (*url.URL, error)` (both pure). `Registry.Imager(cardType)` returns it only for integrations passed as built-ins to `NewRegistryWithPlugins`; a plugin implementing the interface is ignored. `Fetcher.Last(reg, card)` returns the cached value (stale or not) without fetching, nil if none.
- [x] AC2 — `Fetcher.Image(ctx, reg, card, target)`: target not in `ImageTargets(card, Last)` → `not_found` with no request; a URL whose origin is not the card connection's → `invalid_response` with no request; missing required secret → `missing_secret` with no request; the bound secret is injected only to the connection origin; redirects are not followed (`3xx` → `upstream_status`); `401/403` → `upstream_unauthorized`, other non-2xx → `upstream_status`; body over 2 MiB → `invalid_response`; body whose first bytes are not JPEG (`FF D8 FF`), PNG (`89 50 4E 47 0D 0A 1A 0A`) or WebP (`RIFF????WEBP`) → `unsupported_image` (SVG, HTML, GIF, empty, a lying `Content-Type` included); success returns the bytes and the sniffed type, never the upstream's headers. Request: `GET`, `Accept: image/jpeg, image/png, image/webp`, 10 s deadline.
- [x] AC3 — Limits: at most 2 upstream image requests at once server-wide (a third waits); the same (card key incl. connection + secret revision, target) is fetched once and served from memory for 5 s, concurrent requests share one fetch; failures are cached the same 5 s; the cache holds at most 32 entries and drops expired ones.
- [x] AC4 — Route `GET /api/cards/{cardId}/image?target=<t>`, write class (guests while login is on → `401`, nothing fetched). `405` for other methods; `403 cross_origin` when `Sec-Fetch-Site` is present and neither `same-origin` nor `none`; `400 bad_request` without a target or with one over 128 bytes; `404 not_found` for an unknown card, a link card, a card without images or a target not offered; `409` with the index code (`missing_secret`, `invalid_options`, …); `415 unsupported_image`; `502` with `{error, status}` for other upstream failures. Success: `200`, `Content-Type` = sniffed type, `Content-Length`, `Content-Disposition: inline`, `Cache-Control: no-store`, `Content-Security-Policy: default-src 'none'`, `X-Content-Type-Options: nosniff`. The route shares the values handler's card index.
- [x] AC5 — `image` view: data `{"target": t, "alt"?: text}`; Go check keeps `target` only if it matches `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (else `invalid_value`), cleans `alt` (≤ 100); TS `readImage` mirrors it; shared cases `internal/integration/testdata/image-cases.json`. `image` is added to the views of manifests (Go + TS).
- [x] AC6 — `frigate.camera` card (`frigate` 1.1.0): `connection` (required), `camera` (required text, `^[A-Za-z0-9_-]{1,64}$` else `invalid_format`), view `image`, no stat, TTL 10 min, 2×2. Fetch sends no request and returns `{"target": camera, "alt": camera}`. Targets: exactly the saved camera. URL: `{base}/api/{camera}/latest.jpg?height=480` (sub-path kept).
- [x] AC7 — Event thumbnails: `frigate.events` items carry `image: "card-image:<id>"` for event ids matching `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (others: no image). The `list` checker keeps `image` when it is the YouTube thumbnail form or exactly `card-image:` + that target charset, nothing else (Go `CardImagePattern` + TS `CARD_IMAGE`, shared cases in `list-cases.json`). Targets of a `frigate.events` card: the ids in its last fetched value only. URL: `{base}/api/events/{id}/thumbnail.jpg`.
- [x] AC8 — UI: the camera card shows an `<img>` with `alt` ("Snapshot of {camera}" / "Imagen de {camera}"), `loading="lazy"`, `width`/`height`, `src=/api/cards/<id>/image?target=<camera>&v=<n>`, a new `v` every 10 s while the page is visible; on load failure a text ("Image not available" / "Imagen no disponible") and the next tick retries. List thumbnails with a card image reference load from the same route whatever the remote-images setting; failed ones are dropped. No `<img>` when the card has no value (guests get `sign_in_required`). All texts in `en`/`es`.
- [x] AC9 — Playwright against the real server and a fake Frigate: signed in, the camera image and event thumbnails load (natural width > 0) from `/api/cards/…/image`; a guest sees "Sign in to see this card", no `<img>`, a direct request to the route gets `401`, and the fake receives no image request; the page's CSP `img-src` is unchanged (`'self' data:` with remote images off). README entry; Go/TS tests, lint, build pass; initial JS gzip size reported.

## Design notes
See ADR 0047. Files: `internal/integration/image.go` (Imager, `Fetcher.Image`, sniffing, cache), `internal/server/images.go` (route), `internal/integration/frigate/images.go`, `web/src/lib/components/cards/ImageView.svelte`, `web/src/lib/integrations/views.ts` (`readImage`, `CARD_IMAGE`, `cardImageURL`).

## Security considerations
- Q5 = A: the browser only ever names `(card id, target)`; targets come from the saved card (camera) or the card's last fetched value (event ids), never from a URL; the upstream URL is built by built-in Go code and must be on the card connection's origin. Plugins cannot serve images.
- Q6 = A: magic-byte check, sniffed `Content-Type`, `nosniff`, `Content-Disposition: inline`, `no-store`, `default-src 'none'`, ≤ 2 MiB, ≤ 2 upstream fetches at once, 5 s shared cache; no upstream header reaches the browser; no redirects followed.
- Q7 = B: the route is write class; guests get `401` before any lookup or upstream request; cards of the private `frigate` integration give guests no value, so no `<img>` either.
- Cross-site `<img>` embedding of the route is refused (`Sec-Fetch-Site`), so another site cannot make a signed-in browser trigger upstream requests.
- CSP of pages unchanged: `img-src 'self' data:` (plus `http: https:` only while remote icons are allowed, ADR 0011).

## Test strategy
- Endpoints from Frigate's OpenAPI (`docs/static/frigate-api.yaml` in the Frigate repo): `GET /{camera_name}/latest.{extension}` with `height`, `GET /events/{event_id}/thumbnail.{extension}`; both need the `camera` role on port 8971.
- Handcrafted fixtures: tiny valid JPEG/PNG/WebP headers, SVG/HTML/GIF bodies, a lying `Content-Type`, an oversize body; `httptest` upstreams; server tests with a fake gate. Playwright with a fake Frigate in the e2e file. No network.

## Risks / open questions
- None open. HA camera entities deferred (see Scope).

## Decisions taken while implementing
- `Cache-Control: no-store` on images as Q6 = A says (not `private, max-age`); the UI forces reloads with a changing `v` parameter, and the server's 5 s cache keeps many viewers from multiplying upstream requests.
- List items point at images with a card-relative reference (`card-image:<target>`) instead of a full same-origin path: values are cached per key and shared by identical cards, so they cannot carry a card id. The UI builds `/api/cards/<id>/image?target=…`.
- The whole image route is write class (not only for private integrations), as ADR 0033 Q7 = B describes the route; HA cameras, when added, will follow the same rule.
- Cross-site requests are refused through `Sec-Fetch-Site` (hardening beyond Q6; same-site requests are refused too, so another app on a sibling host cannot embed the images).
- Redirects from the image endpoints are not followed; snapshots are asked for at `height=480`; camera card TTL 10 min (its value only names the camera), refresh every 10 s while the page is visible.
- Event thumbnails need the card's cached value: the server only serves ids it listed. The `frigate` integration moves to 1.1.0.
- ADR number 0047 (0044 and 0046 may be taken by milestones in progress on other branches).
- HA `camera.*` entities deferred (Scope): an `Imager` on `homeassistant` plus a camera card type, no route change.
