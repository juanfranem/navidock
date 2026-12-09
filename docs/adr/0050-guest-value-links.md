# 0050 — Guests get card values without links to the connection

Status: accepted. Maintainer answer: issue #87 = A. Follows [ADR 0049](0049-guest-config-redaction.md) (guests do not get connection addresses from `/api/config`) and [ADR 0045](0045-frigate-events.md) Decision 5 (private integrations).

Amended by [ADR 0064](0064-posters-view-and-artwork.md): the rewrite also removes every card image reference (`image: card-image:...`) from the data guests receive.

## Context
After ADR 0049, `/api/config` no longer tells guests where each connection points. The card values in `/api/values` still did: Unraid container web-UI links (`[IP]` is the Unraid host) and the Unraid host-name fallback, Jellyfin item links, Sonarr/Radarr/Lidarr queue and calendar links, Bazarr count links, and any non-private plugin.

Options (#87): **A** drop, for callers without write access, item links that point at the card's connection; B a per-connection "hide from guests" switch; C keep it and document it.

## Decision
A. For callers `canWrite` refuses, every value of a card with a connection is rewritten before it is sent:
- **Links.** Every `url` (at any depth of the view data) is removed when its host is the connection's host, a LAN host (private, loopback, link-local, unspecified or 100.64.0.0/10 IP; a host whose last label is numeric or hex, which browsers read as IPv4; a single-label name; a `.local`, `.lan`, `.internal` or `.home.arpa` name), or a host `integration.Origin` cannot normalise (fail closed: full-width or numeric hosts a browser would still open). The host is compared, not the origin: Unraid web-UI links use the same host on other ports. Links to other public hosts stay. LAN links are dropped too because the same server often answers under another name (the connection uses `tower.lan`, Unraid returns links with its LAN IP), and a container on its own network has its own LAN IP.
- **Text.** In display text (`name`, `title`, `label`, `subtitle`, `summary`, `source`, `alt`, `place`, `state` (free text in `entities`, e.g. a "Local IP" sensor), and the stat label and value; never ids, `titleKey`/`labelKey` or images, which actions and translations depend on), the connection's host as a whole token, with an optional port, becomes the connection's name, and LAN IPv4 addresses (with an optional port) become `…`. This covers the Unraid host-name fallback and *arr health messages such as "Unable to communicate with qBittorrent (192.168.1.10:8080)". Guests already get the connection name from `/api/config` (ADR 0049).
- The walk is generic, not per view: views only carry links in `url` keys (`CheckValue` refuses unknown keys), and plugins get the same treatment as built-ins.

The cached result is shared by every caller, so the rewrite works on a copy. Link cards are unchanged: the admin chose to show those URLs.

## Consequences
- Guests see the same titles, counts and states, without links to the server.
- A link or text naming the server by a public name other than the connection host is not caught.
- Text masks only the connection host and LAN IPv4: other LAN names ("qbittorrent:8080", "nas.lan") and IPv6 addresses in messages reach guests; links to them are dropped.
- With a short single-label connection host (`http://media:8096`), a title that is that word ("Media") shows the connection name to guests; cosmetic.
- Hostile plugins are not contained: a non-private plugin receives the connection origin and can spell it in any form. This protects against honest integrations leaking the address, not against a malicious one (plugins are trusted at install, ADR 0021).
- One decode and encode per guest card per poll; small values, cheap enough for the guest view.
