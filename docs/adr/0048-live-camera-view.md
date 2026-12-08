# 0048 — Live camera view (snapshot refreshed every 2 s)

Status: accepted (M6e). Security answer: [ADR 0033](0033-m6-security-decisions.md) Q8 = A — "live" is the snapshot refreshed every 2 s while a camera dialog is open, through the Q5 route and the Q6 limits. Builds on [ADR 0047](0047-card-images.md); does not reopen it.

## Context
The image cache of ADR 0047 keeps an image 5 s from the end of its fetch. A dialog asking every 2 s would mostly get the cached frame: requests at 0, 2, 4, 6 s fetch upstream only at 0 and 6 s, so the picture changes every ~6 s, not every 2 s. Q8 bounds the live view at "≤ 1 viewer refresh per 2 s per camera"; Q6 says the shared cache is "≤ 5 s".

## Decision 1 — A 2 s freshness window for live requests
- The route takes `live=1` (any other value or none: the normal path). `Fetcher.LiveImage` is `Fetcher.Image` with one more reason to fetch: the cached entry finished and its fetch **started** ≥ 2 s ago. Measured from the start, so a viewer asking 2 s after its previous request (the UI waits for the previous frame first) always gets a new frame.
- **Live targets only.** An `Imager` may also implement `LiveImager.LiveTarget(card, target) bool`; `live=1` is honoured only for targets it reports as live, everything else (and every target of an `Imager` without it) takes the normal 5 s path. Frigate: only the camera card's snapshot; event thumbnails never change, so `live=1` on them cannot turn an events card into up to 20 fetches every 2 s.
- **Replaced in place.** A live refetch of a cached (unexpired) frame swaps the entry under the same key: the cache does not grow, so it never evicts another image, never runs the cap check and is never `busy` — the cached frame is never lost to a refusal. Only a new or expired entry goes through pruning and the cap, as in ADR 0047.
- One entry per (card key, target), shared by both paths: normal card views get the fresher frame; a running fetch is always shared. So, per camera, **at most one upstream fetch starts every 2 s** however many dialogs are open, and normal views still start at most one per 5 s. The semaphore of 2, the 32-entry cap, the 10 s deadline, the size and magic-byte checks and the `not_found` rules are unchanged. Failures are cached the same way (a live viewer retries after 2 s).
- Rejected: a global 2 s TTL (every card view would fetch 2.5× as often, for nothing); a per-viewer counter (the bound in Q8 is per camera, and the cache already gives it).

## Decision 2 — Same image size
The dialog reuses the `height=480` snapshot (≈ 853 × 480 at 16:9). Rejected for now: a `size=large` (`height=720`) target with its own cache key — while a dialog is open the card would keep fetching the small one too (two upstream fetches per camera instead of one), and 480 px is enough for a dialog on phones, tablets and most laptops. It can be added later within Q6 (≤ 720) without a new security decision.

## Decision 3 — UI
- Outside edit mode the `image` view's snapshot is a button that opens a native modal `<dialog>` (focus kept inside by the browser, Escape and a Close button, focus back to the snapshot button, labelled with the camera name). It is mounted only while open: no request when closed.
- The refresher asks for the next frame 2 s after the previous one loaded or failed (never two at once), only while the page is visible; hidden → paused, visible again → reload at once. A Pause/Resume button, an "Updated &lt;time&gt;" line and "Paused" / "Image not available" states.
- Event thumbnails get no dialog: they are fixed pictures of past events.

## Consequences
- No new route, transport, header or CSP change; guests still never reach the route (write class).
- Upstream load of an open dialog: one ~50–150 kB snapshot every 2 s per camera, shared by all viewers.
