# M12e — Chart history kept by the host

Design: [ADR 0059](../adr/0059-chart-and-gauge-views.md), section "History kept by the host" (binding). Part 2 of [M12d](m12d-chart-gauge-views.md), whose AC8–AC9 are moved here. Builds on [ADR 0016](../adr/0016-integration-polling-and-cache.md) (cache key, on-demand fetching).

## Goal
A built-in integration whose service only gives a current number can call `env.Record("load", n)` in `Fetch` and get back the recent readings as chart points, ready to put in a `chart` series. The host keeps them in memory, bounded, without any background work.

## Scope
- In:
  - `integration.Env.Recorder` and the nil-safe method `Env.Record(series, v) []ChartPoint`.
  - The fetcher's in-memory history store: keyed by the card's cache key and the series name, capped per series, per card and in total, pruned by `Retain`.
  - Docs: `new-integration` skill note, ADR 0059 status line, M12d spec cross-reference.
- Out (explicitly deferred): any real card using it (M13b, M14e); a `record` key for plugins (plugins get no recorder and return ready-made points); persistence across restarts; any UI change (the views exist since M12d).

## Acceptance criteria
Each one is verified by Go tests through a fake integration and the `Fetcher` with an injected clock (no sleeps).
- [ ] AC1 — recording: a fake `chart` card calls `env.Record("load", n)` and returns the points. Fetches spaced by the TTL give 1, 2, 3… points, oldest first, the new one last, each `T` the fetch time (RFC 3339, UTC, whole seconds) and `V` the recorded number; the value passes `CheckValueWith("chart", …)` unchanged. A sample in the same second as the previous one replaces it.
- [ ] AC2 — sharing and keys: two identical cards share one series; a card with other options, another connection secret revision or another integration version has its own. Restart: a new `Fetcher` starts again from one point.
- [ ] AC3 — holes: a sample later than `max(3 × TTL, 2 min)` after the previous one is preceded by a `null` point (time strictly between the two samples); a gap of exactly that long is not a hole; the result still passes the chart checker (null only between two numbers).
- [ ] AC4 — per-series bound: a series never holds more than 150 points, the oldest go first; the limit is `MaxChartPoints` (a test asserts the constant used is the chart's limit).
- [ ] AC5 — per-card and total bounds: a fifth series name for one card, a name outside `^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$` and a non-finite or out-of-range number are not stored (`Record` returns just the new point); with 200 series stored, a new one evicts the series written longest ago, not the others.
- [ ] AC6 — pruning: `Retain` drops the series of cards it does not keep; a fetch that records after its card was removed (during or after `Retain`) stores nothing; the store is empty again once every card is gone.
- [ ] AC7 — safety and contract: with `Env.Recorder` nil (connection tests, actions, image requests, unit tests of an integration) `Record` returns just the new point at `Env.Now` and does not panic; concurrent fetches recording different and the same series pass `go test -race` (CI runs `-race`; locally only if cgo is available); existing integrations compile and behave unchanged; plugins have no access (the declarative runtime does not use `Record`; asserted by the fact that `Env` is the only way in and the plugin package does not reference it).
- [ ] AC8 — docs: the `new-integration` skill explains how to use `Env.Record` (series names, caps, holes, restart, TTL cadence, plugins excluded); the ADR 0059 / M12d spec / roadmap-facing text no longer says the recorder is still to come; `npm run lint:docs` and the docs build pass.

## Design notes
- API (ADR 0059):
  ```go
  // Env.Recorder is set by the fetcher for card fetches only.
  Recorder func(series string, v float64) []ChartPoint
  func (e Env) Record(series string, v float64) []ChartPoint
  ```
- Store (`internal/integration/history.go`): `map[cardKey]*cardHistory`, each with `map[series]*ring`; a ring is a slice of `{unix int64, v float64}` with NaN marking a hole, at most 150 entries; every write stamps the ring with an increasing sequence number, and the smallest stamp is evicted at the 201st series. One mutex of its own, never held while `f.mu` is taken.
- The recorder closure is built in `Fetcher.fetch` over the card's cache key and TTL; the sample time is the fetcher's clock at the `Record` call. The hole time is `previous + threshold`, which is later than the previous sample and earlier than the new one.
- `Retain` also gives the history the kept set, so a later `Record` of a removed card is refused. Leading holes are never returned (the checker would drop them anyway).
- A sample is stored when `Record` is called, whether or not the fetch then succeeds.

## Security considerations
- No new outbound request, secret, route, remote resource or stored file. Series names come from integration code, never from a request; the store key is derived by the host. Memory is bounded by the caps (about 480 KiB of samples at most). No open security decision.

## Risks / open questions
- Recorded charts have holes while nobody looks and start empty after a restart (accepted in ADR 0059); the first card using the recorder (M13b) should say so in its user docs.
