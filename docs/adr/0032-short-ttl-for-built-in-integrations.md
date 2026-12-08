# 0032 — Shorter TTLs for built-in LAN integrations and TTL-aware polling

Status: accepted. Amends [ADR 0016](0016-integration-polling-and-cache.md) (TTL clamp and browser poll interval).


> **Note (ordering with M5):** [ADR 0026](0026-live-cards-short-ttl.md) (M5b) lowers the global TTL floor to 30 s first and adds live-card polling. This ADR then lowers the floor for built-in LAN integrations to 10 s and makes polling follow the shortest shown TTL (10–60 s). Plugin cards keep a 5 min floor (see the M6a amendment below).

## Context
ADR 0016 clamps every card TTL to [5 min, 24 h] and the browser asks for values every 60 s. That suits public APIs with quotas (AEMET, feeds). Home Assistant entity states (ADR 0030) on the LAN change by the second; a door sensor or light shown 5 minutes late makes the card misleading, and M6b toggles need the new state to show soon after a change made elsewhere. ADR 0016's other properties must hold: nothing fetched while nobody looks, single-flight per key, ≤ 4 concurrent fetches. External plugins (M8) can point at any public API, so their floor should not drop.

## Options
1. **Lower the floor for built-ins only** (`MinBuiltinTTL` = 10 s; plugins keep `MinTTL` = 5 min) and make the browser poll interval follow the shortest TTL among the shown integration cards, bounded to [10 s, 60 s].
2. **Lower the floor for everyone** to 10 s. Simplest, but a plugin could make every open tab hit a third-party API every 10 s.
3. **Push** (HA WebSocket → server → SSE to the browser). Real-time; rejected in ADR 0030 (background connections, idle cost, a second transport).

## Decision
Option 1.
- `internal/integration`: `MinBuiltinTTL = 10 * time.Second`; `NewRegistryWithPlugins` clamps built-in card TTLs to [`MinBuiltinTTL`, `MaxTTL`] and plugin card TTLs to [`MinTTL`, `MaxTTL`] as today (`internal/plugin` keeps clamping with `MinTTL`). Existing built-ins keep their TTLs (news 15 min, AEMET 30 min).
- The catalog already serves `ttlSec`. The values poller in the UI uses `interval = clamp(min ttlSec of the integration cards on the shown board, 10 s, 60 s)`, recomputed when the board's cards change; link status polling is unchanged (60 s).
- The error back-off (ADR 0016) is unchanged in shape: `min(TTL, 5 min · 2^n)` is capped by the TTL, so a broken HA instance is retried every 15 s at most — acceptable on the LAN, and the card shows the error meanwhile. *(Superseded by ADR 0026 and the M6a amendment: errors back off at least 5 min.)*

## Consequences
- A board with an HA card polls `/api/values` every 15 s while visible; boards without short-TTL cards keep 60 s. Server work per poll is cache lookups unless a TTL expired.
- Upstream traffic is still bounded by TTL × cards and stops when the tab is hidden.
- Built-ins choosing a short TTL is a code-review decision (only LAN services with no quota should go below 5 min); M6a adds that rule to the `new-integration` skill.

## Amendment (M6a)
As implemented in M6a: `MinBuiltinTTL` = 10 s for built-in cards; plugin cards are clamped to `MinTTL` = 5 min in the registry (the same floor `internal/plugin` applies), not to ADR 0026's 30 s. The error back-off keeps ADR 0026's shape, `max(min(TTL, 5 min · 2^(n-1)), 5 min)` (`backOff` in `fetcher.go`): a failing card, HA included, is retried after at least 5 min, so a revoked token does not hit Home Assistant every 15 s. The card shows the error meanwhile.
