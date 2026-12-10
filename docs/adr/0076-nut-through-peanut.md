# 0076 — NUT UPS data through PeaNUT's HTTP API, not the upsd protocol

Status: accepted (design for [M19d1](../specs/m19d1-truenas-nut.md)). Reading upsd directly stays an open security question of that spec (Q2); this ADR is the part that needs no answer.

## Context
The roadmap asks for "NUT / PeaNUT (UPS for anyone without Unraid)". There are two ways to read a UPS served by Network UPS Tools:

- **upsd itself**: a line-based text protocol on TCP port 3493 (`LIST UPS`, `LIST VAR <ups>`; `USERNAME`/`PASSWORD` are only needed for commands and `SET`; optional `STARTTLS`). See the [NUT network protocol](https://networkupstools.org/docs/developer-guide.chunked/net-protocol.html) and the [variable names](https://networkupstools.org/docs/developer-guide.chunked/apas02.html) (`ups.status`, `battery.charge`, `battery.runtime`, `ups.load`, `ups.realpower`).
- **PeaNUT**, a popular web front end for NUT, with a JSON HTTP API: `GET /api/v1/devices` (an array, one flat object of NUT variables per UPS; `?meta=true` adds `peanut.device_id` and `peanut.server`) and `GET /api/v1/devices/{ups}` (one flat object). API calls need HTTP Basic unless `AUTH_DISABLED=true`; `BASE_PATH` lets it live under a sub-path. Sources: [PeaNUT README](https://github.com/Brandawg93/PeaNUT), [`devices/route.ts`](https://github.com/Brandawg93/PeaNUT/blob/main/src/app/api/v1/devices/route.ts), [`devices/[device]/route.ts`](https://github.com/Brandawg93/PeaNUT/blob/main/src/app/api/v1/devices/%5Bdevice%5D/route.ts). Homepage's `peanut` widget reads the same endpoint.

Every built-in today talks HTTP through `env.HTTP` (ADR 0018 outbound rules, ADR 0023 secret injection). Nothing in the host opens a raw TCP socket to a user address.

## Options
1. **PeaNUT over HTTP.** Fits the integration contract unchanged: URL connection, optional Basic secret (ADR 0062, already used by Transmission and NZBGet), `httptest` fixtures. Needs PeaNUT running next to NUT (a one-container install; Homarr/Homepage users often already have it). *Chosen for M19d1.*
2. **upsd over TCP.** No extra container, but a second outbound path (a dialer that must repeat the address rules of ADR 0018 and the origin binding of ADR 0023 for a `host:port` that is not a URL), a hand-written protocol parser, and, for servers that require it, a password sent in clear on the line unless `STARTTLS` is set up. That is a new way to reach user addresses and possibly to send a password: a maintainer decision (spec Q2).
3. **Both now.** Twice the work for the same card; option 2 is still blocked.

## Decision
- Integration id **`peanut`** (it talks to PeaNUT; a future direct reader would be a separate `nut` integration so neither changes the other's connection shape). Category `server`. Name in the UI: "NUT (PeaNUT)".
- Connection: URL (sub-path kept for `BASE_PATH`), optional `username` field, optional Basic secret, `InsecureTLS` allowed. The Test sends `GET /api/v1/devices` and passes on a JSON array.
- One card, `peanut.ups`, built like `unraid.ups` (M13b) so both UPS cards look the same: `gauge` view with battery charge and load (watts from `ups.realpower` when present), stat = runtime in minutes with the status words as its label. Option `ups` (the NUT UPS name; empty = the first device PeaNUT lists).
- NUT values arrive as strings or numbers (`Record<string, string | number>`); the parser accepts both and ignores anything else.
- `ups.status` is a space-separated list of flags; the card maps `OL`, `OB`, `LB`, `CHRG`, `DISCHRG`, `RB`, `OVER`, `BYPASS`, `OFF`, `FSD` to fixed i18n words (unknown flags are dropped) and derives the gauge levels from them, as `unraid.ups` does from apcupsd's text.

## Consequences
- Users without PeaNUT cannot use the card until Q2 is answered and a `nut` integration is built; the docs page says so and links PeaNUT.
- No new host code and no new dependency.
- A later `nut` integration can reuse the status-flag mapping and the gauge building (move them to a small shared package at that point, not before).
