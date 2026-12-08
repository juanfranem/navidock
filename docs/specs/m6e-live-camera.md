# M6e — Live camera view 🔒

## Goal
A signed-in user (or anyone while login is off) clicks a camera snapshot and watches the camera "live": a dialog with the snapshot refreshed every 2 s while it is open and the page is visible ([ADR 0033](../adr/0033-m6-security-decisions.md) Q8 = A).

## Scope
- In: an accessible modal dialog opened from the `image` view (the `frigate.camera` card); a 2 s refresh through the existing image route with `live=1`; a 2 s freshness window for live requests in the image cache ([ADR 0048](../adr/0048-live-camera-view.md)); "last updated" time, paused and failed states, a Pause/Resume button; i18n en + es.
- Out (explicitly deferred): video streams (MJPEG, go2rtc: Q8 B/C), a larger dialog image (the 480 px snapshot is reused, ADR 0048), a dialog for event thumbnails (they are fixed pictures, nothing to refresh), Home Assistant cameras.

## Acceptance criteria
- [x] AC1 (Go, fetcher): `LiveImage` serves the shared cached image while it is running or was *started* less than 2 s ago, else starts one new upstream fetch that replaces the entry; plain `Image` keeps the 5 s cache (a live fetch also refreshes what cards get). Concurrent live callers share one fetch; the 2-fetch semaphore, 32-entry cap, checks and `not_found` rules are unchanged.
- [x] AC2 (Go, route): `GET /api/cards/{id}/image?target=t&live=1` uses `LiveImage`; any other `live` value, or none, uses `Image`. Same headers, errors, write class and cross-site refusal as before.
- [x] AC3 (Vitest): the live refresher asks for the next frame 2 s after the previous one loaded or failed (never overlapping requests), only while the page is visible; it pauses while hidden and reloads at once when visible again; Pause stops it, Resume reloads at once; `stop()` cancels everything. `cardImageURL` adds `live=1` when asked.
- [ ] AC4 (UI): outside edit mode the card snapshot is a button ("Live view of <camera>") that opens a native modal `<dialog>` labelled with the camera name; Escape and the Close button close it and focus returns to the snapshot button. In edit mode the snapshot is not a button.
- [ ] AC5 (UI): the dialog shows the larger snapshot from `…&live=1&v=<n>`, a "Updated <time>" line, "Paused" while paused, "Image not available" when the last frame failed; all strings in en + es.
- [ ] AC6 (e2e): against the local fake Frigate — open/close with Escape and the button, focus return, one image request every 2 s while open (with the clock), none after close, Spanish texts.

## Design notes
- Server: one extra method on the fetcher, `LiveImage`, and the `live=1` switch in `imageHandler`. Cache entries record when their fetch started; a live request starts a new fetch only when the entry finished and started ≥ 2 s ago. See ADR 0048.
- UI: `web/src/lib/integrations/live.ts` (pure refresher, takes a `VisibilitySource` and timers) + `LiveDialog.svelte`; `ImageView.svelte` wraps the snapshot in a button when `interactive`. `IntegrationCard` passes `interactive={!editMode.editor}`.
- The dialog is mounted only while open (no request when closed) and closes itself with `dialog.close()` on unmount, giving focus back to the opener like `FormDialog`.

## Security considerations
- No new route, transport, CSP change or outbound destination; same write class (guests never see the card or reach the route), same Q6 checks and limits (≤ 2 concurrent upstream fetches, ≤ 2 MiB, 32 entries).
- Upstream load is bounded per camera, not per viewer: ≤ 1 new upstream fetch per 2 s per (card key, target), however many dialogs are open (Q8 A: "≤ 1 viewer refresh per 2 s per camera"). The cache stays ≤ 5 s (Q6 "≤ 5 s").
- No open security question.

## Risks / open questions
- A 480 px snapshot is upscaled on large screens; a `size` parameter (≤ 720, separate cache key) can be added later without a new security decision.
