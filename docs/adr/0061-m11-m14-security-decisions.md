# 0061 — M11–M14 security decisions (widgets, artwork, new integrations)

Asked in [#110](https://github.com/juanfranem/navidock/issues/110) (questions Q1…Q12).

Status: **accepted** — the maintainer answered [#110](https://github.com/juanfranem/navidock/issues/110): `recommended`, which the issue defines as `1B 2B 3B 4A 5A 6A 7A 8B 9A 10A 11A 12B`.

## Context

The post-1.0 roadmap (M11–M14) adds cards that send typed text to other sites, read private calendars, show artwork, and sign in to services in ways the host did not have. Earlier answers stay as they are and are not reopened: secrets live in `secrets.json`, are write-only and bound to the origin they were typed for ([ADR 0019](0019-m4-security-decisions.md)); LAN addresses are allowed, link-local and metadata addresses refused, no local after public (ADR 0019 Q3); images reach the browser only through the same-origin image route with its limits, for signed-in users ([ADR 0033](0033-m6-security-decisions.md) Q5–Q7, [ADR 0047](0047-card-images.md)).

## Decisions

### M11 — Widgets

- **Q1 = B — Web search card (M11c).** A fixed list of engines (DuckDuckGo, Google, Bing, Brave, Startpage, Kagi, Qwant, Ecosia) plus a custom address with a `%s` placeholder, `http`/`https` only, set by whoever can edit the board. The browser opens the engine; the server never sees the typed text.
- **Q2 = B — Where an iCal address is kept (M11e).** As a secret: a new "secret address" kind of connection secret, write-only, never in exports. The outbound rules of news feeds apply to the fetch.
- **Q3 = B — Who sees calendar events (M11e).** Signed-in users only, as Frigate: guests get "sign in to see this".

### M12 — Artwork

- **Q4 = A — Posters and covers from Jellyfin and the \*arr apps (M12a, M12b; reopens M5-Q1).** Yes, through the image route as it is: signed-in users only (everyone while login is off). Guests see the same cards without covers.
- **Q5 = A — Where \*arr posters come from (M12b).** Only from the \*arr server itself (its `MediaCover` files), same connection, same key. Remote addresses the app reports (TMDB, TVDB, fanart) are never fetched.

### M13 — More from today's integrations

- **Q6 = A — Home Assistant camera entities (M13a).** Yes: signed-in users only, the card's saved entities only, a snapshot and not a stream, through the image route.
- **Q7 = A — Unraid system info, shares, UPS, notifications (M13b).** Yes, read-only, with the wider read permissions listed in the docs. A card whose permission is missing says which one. Notification texts are for signed-in users only.
- **Q8 = B — News thumbnails (M13d).** Loaded by the browser directly, only while "Load icons from other sites" is on, `https` only (as YouTube thumbnails, M7-Q1 = B). The image host sees the viewer's IP; the server fetches nothing.

### M14 — New integrations

- **Q9 = A — User name + password over HTTP Basic (M14a, M14b, M14e).** Allowed: the user name is a normal connection field, the password is the secret, the host builds the `Authorization: Basic` header and sends it only to the connection's origin.
- **Q10 = A — Sign-in that returns a session (M14a, M14b).** Allowed for qBittorrent and Pi-hole v6: the host posts the saved password to that service's login address on the same bound origin, keeps the session in memory only (never on disk, never sent to the browser) and signs in again when it expires.
- **Q11 = A — Plex (M14d).** Allowed, with a warning in the connection form that a Plex token reaches the whole account. The token is sent only to the user's server address, never to `plex.tv`.
- **Q12 = B — Docker without Portainer (M14f).** Through a URL to a Docker socket proxy the user runs (for example limited to `GET /containers/json`), read-only, no key. NaviDock never mounts the Docker socket.

## Consequences

- M11c, M11e, M12a, M12b, M13a, M13b, M13d, M14a, M14b, M14d, M14e and M14f are unblocked.
- Two host mechanisms are new and each needs its own design before its first user: the "secret address" secret (Q2) and the two sign-in ways, Basic and login-then-session (Q9, Q10). Both stay host-side: an integration never sees the password, as with keys today. Plugins do not get them unless a later decision says so.
- The image route stays write class for every integration (Q4, Q6): no per-integration exception.
- Each milestone's spec repeats the answers it relies on and its pull request gets the security review.
