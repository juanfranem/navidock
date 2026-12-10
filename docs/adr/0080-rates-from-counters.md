# 0080 — Traffic rates from cumulative counters with `Env.Record`

Status: accepted (architecture, [M19f3](../specs/m19f3-opnsense.md)). Builds on [ADR 0059](0059-chart-and-gauge-views.md) (`chart` view and the host's in-memory history, `Env.Record`). No security impact.

## Context
OPNsense's `GET /api/diagnostics/traffic/interface` (source: [`TrafficController.php`](https://github.com/opnsense/core/blob/master/src/opnsense/mvc/app/controllers/OPNsense/Diagnostics/Api/TrafficController.php), [`traffic_stats.php`](https://github.com/opnsense/core/blob/master/src/opnsense/scripts/interfaces/traffic_stats.php)) answers `{"interfaces": {"wan": {"name": "WAN", "inbytes": …, "outbytes": …, …}}, "time": <unix seconds, float>}`: byte counters since boot, not rates. The OPNsense dashboard computes rates from two polls, or reads `GET /api/diagnostics/traffic/stream/<interval>`, a `text/event-stream` that sends deltas every interval. A card wants "download / upload now" and a short history.

## Options
1. **Show totals only.** No state, but "1.2 TB since boot" is not what a traffic card is for.
2. **Read the event stream.** Open `stream/1`, wait for the second event (the first one is measured from the start of the script), close. Correct rate on the first fetch; but every fetch holds a connection for 1–2 s, needs an SSE reader and a read deadline in the package, and is the only streaming request in the code base.
3. **Two samples through `Env.Record`.** *Chosen.* Each fetch records the counters (`in.total`, `out.total`); the previous point of the returned series gives `Δbytes / Δtime`; the rate is recorded as `down` and `up` and those two series are the chart. Uses what ADR 0059 already keeps in memory; one short `GET` per fetch.

## Decision
- Rate (bits per second) = `(bytes_now − bytes_prev) × 8 / (time_now − time_prev)` using the times of the two recorded points (the host's clock at each fetch; OPNsense's own `time` would need a fifth series, over ADR 0059's limit of 4, and request latency is small against a 30 s step). No rate when there is no previous point (first fetch, restart, a hole of ADR 0059's `max(3 × TTL, 2 min)`), when `Δtime ≤ 0`, or when a counter went down (reboot or wrap): those fetches record a `nil` rate point (a hole in the chart) and leave the stat out.
- The card records 4 series (`in.total`, `out.total`, `down`, `up`) — the ADR 0059 per-card limit — and sends only `down` and `up` in the value. Counters are recorded as float64 (exact up to 2^53 bytes ≈ 9 PB).
- Without a recorder (unit tests of `Fetch` with a plain `Env`, Test button) `Record` returns only the new point, so the card shows "no rate yet"; tests use a fake recorder.
- The docs say the chart starts empty and fills at the card's refresh rate, and is emptied by a restart (as every ADR 0059 chart).

## Consequences
- The first value after a restart or after adding the card has no rate; the second one (one TTL later, 30 s) has.
- Any later integration with byte counters (UniFi classic API, Traefik metrics, SNMP) can use the same few lines; they stay in the package until a second user appears.
</content>
