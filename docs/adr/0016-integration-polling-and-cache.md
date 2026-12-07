# 0016 — Server-side fetching and caching of integration values

## Context
Integration data must be fetched by the server (API keys must not reach the browser; upstreams send no CORS headers; CSP `connect-src 'self'`). Upstreams have quotas (AEMET rate-limits per key and updates forecasts a few times a day; feeds ask polite clients not to poll every minute). NaviDock runs on a Raspberry Pi: idle RAM < 50 MB, and an idle dashboard nobody looks at should cost nothing. The link status checker (M1d, `internal/status`) already solves a smaller version of this: on-demand checks keyed by card id, single-flight, bounded concurrency, TTL cache, pruned when the config changes.

## Options
1. **Background scheduler**: every integration card is refreshed on its interval whether or not anyone is watching. Always-fresh first paint, but spends quota and CPU 24/7 and keeps goroutines and timers per card.
2. **On demand with TTL cache and stale-while-revalidate**: the browser asks for the values of the cards it shows; a value fresher than its TTL is served from memory; an older one is served immediately marked `stale` while one refresh runs in the background; a missing one is fetched and waited for up to a deadline. Same model as `internal/status`.
3. **Browser-driven per-card requests without a server cache**: simple, but every open tab multiplies upstream calls.

## Decision
Option 2, in `internal/integration` (a `Fetcher` next to the registry), reusing the `status` patterns.

- **Cache key**: SHA-256 of `card type + canonical options` (plus, from M4d, the connection id and its secret revision). Two identical cards share one entry; editing a card's options is a new key. Entries whose key no longer belongs to any card are dropped whenever the config ETag changes (`Retain`, as `status` does), so memory is bounded by the cards in the config.
- **TTL** per card type from the manifest (`CardSpec.TTL`), clamped to **[5 min, 24 h]** by the registry (AEMET 30 min, news 15 min). No per-card refresh option in M4: nothing in the roadmap asks for it.
- **Errors keep the last good value**: a failed refresh stores `{error, at}` next to the previous value; the response carries both (the card keeps showing data with a warning). After an error, the next attempt waits `min(TTL, 5 min · 2^n)`, capped at the TTL, so a broken key or feed does not hammer the upstream.
- **Single-flight + bounded concurrency**: at most one fetch per key at a time; at most **4 integration fetches at once** (a semaphore separate from link status checks, so slow feeds cannot starve status pings). Each fetch has a deadline of **20 s** (whole fetch, redirects and second requests included).
- **Size limits**: the integration reads bodies through `integration.ReadBody(resp, max)` (each integration sets `max`; news 2 MiB, AEMET 1 MiB); a serialised `Value` larger than **64 KiB** is refused as `invalid_value`. With ≤ a few dozen integration cards this keeps the cache well under 2 MB.
- **API** `GET /api/values?cards=<id>,<id>` (≤ 200 ids, like `/api/status`): looks cards up in the stored config (the server only fetches for saved cards), waits up to **10 s** for missing values, and answers
  ```json
  { "c9Tr4Ve6": { "value": { "stat": {…}, "data": {…} }, "fetchedAt": "2026-12-07T10:00:00Z",
                  "stale": false, "error": null } }
  ```
  `error` is `null` or `{"code":"upstream_unauthorized","at":"…"}`; `value` is `null` until a first success. Ids that are unknown, not integration cards, or still running past the deadline are left out (the UI shows "loading" and asks again on the next poll). `Cache-Control: no-store`.
- **Browser polling**: the existing `startPolling` (`web/src/lib/status/poller.ts`): every 60 s while the tab is visible, nothing while hidden. The server TTL, not the poll interval, decides upstream traffic.
- **Nothing persists across restarts**: the cache is memory only; after a restart the first view refetches.

## Consequences
- Zero background work and zero upstream traffic while nobody looks at the dashboard; a wall tablet showing it causes at most one upstream fetch per card per TTL.
- First paint after a restart or a cache miss waits for the upstream (bounded by the deadline); later views are instant.
- `internal/status` and the new fetcher share patterns but not code in M4 (status values are not integration values); merging them is a later refactor if it pays off, not a contract change.
- Guests allowed to view the dashboard (ADR 0013 Q1) can trigger fetches only for saved cards and at most once per TTL, the same exposure `/api/status` already has.
