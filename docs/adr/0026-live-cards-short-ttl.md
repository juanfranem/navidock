# 0026 — Live cards: 30 s TTL floor and faster polling

Status: accepted. Amends [ADR 0016](0016-integration-polling-and-cache.md).

## Context
ADR 0016 clamps card TTLs to [5 min, 24 h] and the browser polls `/api/values` every 60 s; a value older than its TTL is served stale while one refresh runs. That suits forecasts and feeds, but "now playing" (M5b) and download queues (M5d) change within minutes: with a 5-minute floor a stream that ended four minutes ago still shows as playing. These upstreams are the user's own LAN services, not rate-limited public APIs.

## Options
1. **Lower the registry floor to 30 s for every card type**, and let the browser poll every 30 s while the board shows a card whose TTL is under 60 s (60 s otherwise). *Chosen.*
2. **Lower the floor only for connections with a user URL** (LAN services). Protects public APIs from a careless built-in or plugin TTL, but the rule needs connection knowledge in the registry and plugins with a `url` field would escape it anyway.
3. **Push updates** (WebSocket/SSE from the server, Jellyfin's own WebSocket). Freshest, but a background connection per upstream contradicts ADR 0016's "zero work while nobody looks" and adds a second transport.

## Decision
Option 1.
- `integration.MinTTL` becomes 30 s (registry clamp [30 s, 24 h]); built-in TTLs stay explicit per card type (live cards 30 s; everything else unchanged).
- The values poller uses `min(60 s, max(30 s, smallest ttlSec among the board's integration cards))`; boards without live cards keep polling every 60 s. Polling still stops while the tab is hidden.
- Stale-while-revalidate is unchanged, so a shown live value is at most about one TTL plus one poll interval old (~60 s).

## Consequences
- With a live card visible, one upstream request per card every ~30 s, only while someone looks. Public upstreams keep long TTLs set by their integrations; plugin manifests may now ask for 30 s too, which the M8 install preview already shows.
- No new transport, goroutine or timer per card.

## Amendment (M5b review)
- **Plugins keep the 5 min floor** (`plugin.MinTTL`); the 30 s floor applies to built-in cards only. Plugins call third-party URLs and a shorter plugin TTL would be a new security decision (STOP list: running third-party plugin code), so the previous behaviour stays until an ADR for live plugin cards.
- **Errors still back off at least 5 min**, whatever the TTL: a live card with a revoked key or a rate-limited upstream does not retry every 30 s (`backOff` floor).
