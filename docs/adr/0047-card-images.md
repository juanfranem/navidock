# 0047 — Card images (camera snapshots and event thumbnails)

Status: accepted (M6d). Security answers: [ADR 0033](0033-m6-security-decisions.md) Q5 = A, Q6 = A, Q7 = B. This ADR does not reopen them.

## Context
M6d shows the latest snapshot of a Frigate camera and a thumbnail per Frigate event. Until now no integration image reached the browser except the exact YouTube thumbnail form (M7e) loaded from `i.ytimg.com`. Q5 = A asks for a same-origin route per saved card, Q6 = A for strict image checks and limits, Q7 = B for signed-in users only. Card values are cached per *key* (type, options, connection, secret revision), shared by identical cards (ADR 0016), so a value cannot contain a card id.

## Decision 1 — `integration.Imager`, built-ins only
```go
type Imager interface {
	// ImageTargets: the targets of card whose image may be served, from its
	// saved options and/or last (its last fetched value, nil if none). Pure.
	ImageTargets(card Card, last *Value) []string
	// ImageURL: the upstream URL of target's image (target already checked
	// against ImageTargets). Pure.
	ImageURL(card Card, target string) (*url.URL, error)
}
```
`Registry.Imager(cardType)` returns it only for integrations registered as built-ins (like `Registry.Actor` in ADR 0043): images from plugins would be a new security decision. The integration never touches the image bytes: the host fetches, checks and serves them, so every rule of Q6 lives in one place. Targets: Frigate camera card → the saved camera; Frigate events card → the event ids in its last fetched value.

## Decision 2 — `GET /api/cards/{cardId}/image?target=<t>`
- **Write class** for every integration (Q7 = B: "the image route is write class"): guests while login is on get `401` from the gate, before any lookup. With login off everyone may use it, as every write-class feature.
- Refuses cross-site requests (`Sec-Fetch-Site` present and not `same-origin`/`none` → `403 cross_origin`): an `<img>` on another site cannot make a signed-in browser trigger upstream requests. Browsers without the header are not refused (same fallback as the CSRF rule of ADR 0005 has for GET).
- The card is looked up in the **same card index** as `/api/values` (saved card, resolved connection, secret revision); the target must be one `ImageTargets` offers with the card's cached value. Unknown card, link card, no imager or a target not offered: one `404 not_found` (no oracle).
- Response headers: sniffed `Content-Type`, `Content-Length`, `Content-Disposition: inline`, `Cache-Control: no-store`, `Content-Security-Policy: default-src 'none'`, `X-Content-Type-Options: nosniff`. Nothing from the upstream response (headers, status text) is passed through. Errors are JSON: `409` index code, `415 unsupported_image`, `502 {error, status}` for upstream failures.
- The UI adds `&v=<n>` to force a reload; the route ignores other query parameters.

## Decision 3 — Fetching (`Fetcher.Image`)
- Same client rules as a fetch (outbound guard, per-connection TLS skip, secret injected only to the bound origin by `secretTransport`, `missing_secret` before any request, User-Agent), plus: the URL's origin must be the card connection's (else `invalid_response`, no request); **no redirects are followed** (a `3xx` is `upstream_status`) — image endpoints do not redirect and nothing needs to leave the bound origin; `Accept: image/jpeg, image/png, image/webp`; a 10 s deadline that starts before waiting for a slot, so a queued fetch gives up (`upstream_timeout`) instead of waiting forever.
- Body ≤ 2 MiB (`invalid_response` above); type from the first bytes only: JPEG `FF D8 FF`, PNG `89 50 4E 47 0D 0A 1A 0A`, WebP `RIFF` + 4 bytes + `WEBP`; anything else (SVG, HTML, GIF, empty) → `unsupported_image`. No re-encoding (Q6 option C was not chosen).
- Its own semaphore of **2** (not the 4 of fetches, so images never starve card values). Results, failures included, are cached **5 s** by `Key(card) + target` (the key includes the connection and the secret revision); concurrent requests share one in-flight fetch; at most 32 entries, running ones included: on insert, expired entries and, at the cap, the oldest finished ones are dropped (a fetch that finishes only drops expired entries, never a fresh one); when all 32 are still running a new image is refused with `busy` (route `503`, `Retry-After: 1`, not cached). Waiting callers stop with their request context; the fetch itself finishes and fills the cache.

## Decision 4 — How values point at images
- **`image` view** (new) for a card that is one image: `{"target": t, "alt"?: text}`. The UI builds `/api/cards/<card id>/image?target=<t>`. Target charset `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (no `/`, no `..`, safe in a path segment).
- **Card image references on `list` items**: `image` may also be `card-image:<target>` (same charset). The value cannot carry the card id (values are shared between identical cards), so the reference is card-relative and the UI completes it with its own card id. The `list` checker (Go `CardImagePattern`, TS `CARD_IMAGE`, shared cases) keeps exactly that form or the YouTube form, nothing else. A reference never makes the browser contact another host, so it does not depend on the "load icons from other sites" setting.
- The camera card's `Fetch` sends no request: its value only names the camera; the image itself is the live part. TTL 10 min.

## Decision 5 — Frigate endpoints
From Frigate's OpenAPI: snapshot `GET {base}/api/{camera}/latest.jpg?height=480` (Q6: downscaled, ≤ 720), thumbnail `GET {base}/api/events/{id}/thumbnail.jpg`. Both need Frigate's `camera` role on port 8971 (a viewer token works). The integration moves to 1.1.0 (event items now carry an image reference).

## Consequences
- One route and one set of checks for every future image (HA `camera.*` entities need only an `Imager` and a card type; deferred).
- Images cost at most 2 concurrent upstream requests and ≤ 32 × 2 MiB of memory in the worst case, usually a few hundred kB for 5 s; nothing is held while nobody looks.
- An event thumbnail is only served while the event is in the card's cached value; the UI only shows items from that value, so in practice they match. A thumbnail asked for after the value was dropped (card edited, value evicted) is `404` and the UI drops it.
