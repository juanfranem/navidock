# 0050 — Guests get card values without links to the connection

Status: accepted. Maintainer answer: issue #87 = A. Follows [ADR 0049](0049-guest-config-redaction.md) (guests do not get connection addresses from `/api/config`) and [ADR 0045](0045-frigate-events.md) Decision 5 (private integrations).

## Context
After ADR 0049, `/api/config` no longer tells guests where each connection points. The card values in `/api/values` still did: Unraid container web-UI links (`[IP]` is the Unraid host) and the Unraid host-name fallback, Jellyfin item links, Sonarr/Radarr/Lidarr queue and calendar links, Bazarr count links, and any non-private plugin.

Options (#87): **A** drop, for callers without write access, item links that point at the card's connection; B a per-connection "hide from guests" switch; C keep it and document it.

## Decision
A. For callers `canWrite` refuses, every value of a card with a connection is rewritten before it is sent:
- **Links.** Every `url` (at any depth of the view data) whose host is the connection's host is removed. The host is compared, not the origin: Unraid web-UI links use the same host on other ports, and they reveal the address just as well. Hosts are normalised like `integration.Origin` (ASCII case, trailing dot, IP form). Links to other hosts stay.
- **Host-name text.** Any display text (`name`, `title`, `label`, `subtitle`, `summary`, `source`, `alt`, `place`; never ids, `titleKey`/`labelKey` or images, which actions and translations depend on) that is exactly the connection's host, and a stat label or value equal to it, becomes the connection's name. Guests already get that name from `/api/config` (ADR 0049), and it is what the admin chose to call the server.
- The walk is generic, not per view: views only carry links in `url` keys (`CheckValue` refuses unknown keys), and plugins get the same treatment as built-ins.

The cached result is shared by every caller, so the rewrite works on a copy. Link cards are unchanged: the admin chose to show those URLs.

## Consequences
- Guests see the same titles, counts and states, without links to the server.
- A link built from the connection but on another host (e.g. a separate public address) is not caught; no built-in integration does this.
- Text that only *contains* the host (e.g. "tower.lan is down") is not rewritten; built-in integrations show the host only as a whole name.
- One decode and encode per guest card per poll; small values, cheap enough for the guest view.
