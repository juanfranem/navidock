# 0079 — Technitium DNS: Bearer API token, last-24-hours stats, third source of the DNS card

Status: accepted (architecture, [M19f1](../specs/m19f1-technitium.md)). Security answers relied on: [ADR 0019](0019-m4-security-decisions.md) and [ADR 0023](0023-integration-connections-and-secrets.md) (a static key in a header, bound to the connection's origin). [ADR 0072](0072-merged-dns-card.md) applies unchanged to the merged card. Pausing blocking is **not** decided here: it is Q5 of the [M19f open security questions](../specs/m19f1-technitium.md#open-security-questions).

## Context
Technitium DNS Server has an HTTP API documented in [APIDOCS.md](https://github.com/TechnitiumSoftware/DnsServer/blob/master/APIDOCS.md):

- **Sign-in.** A user signs in (`/api/user/login`) for a session token that expires, or creates a **non-expiring API token** (`/api/user/createToken` or *Administration → Sessions → Create Token*) "with the same privileges as that of the user account" and recommends a separate user with limited permissions. From version 15.0 the token goes in `Authorization: Bearer <token>`; the `token` query parameter is kept "for backward compatibility".
- **Answers.** Always JSON with `status`: `ok`, `error` (with `errorMessage`), `invalid-token` ("a session has expired or an invalid token was provided"), `2fa-required`. These come with HTTP `200`.
- **Stats.** `GET /api/dashboard/stats/get?type=LastHour|LastDay|LastWeek|…&utc=true` (permission *Dashboard: View*) gives `response.stats` (`totalQueries`, `totalNoError`, `totalServerFailure`, `totalNxDomain`, `totalRefused`, `totalAuthoritative`, `totalRecursive`, `totalCached`, `totalBlocked`, `totalDropped`, `totalClients`, zone counts) and `response.mainChartData` (`labels` in UTC with `utc=true`, `datasets[]` with `label` `Total`, `Blocked`, … and `data[]`). It also carries top clients and domains, which are not read.

## Options
1. **Session sign-in with the user's password** (`/api/user/login`). A password session ADR 0061 Q10 does not allow for Technitium, and nothing gained over a token.
2. **API token in the `token` query parameter.** Works on all versions, but puts the token in every URL (reverse-proxy and access logs).
3. **API token as `Authorization: Bearer`.** *Chosen.* Same mode as Proxmox, Seerr or qBittorrent's key; the token stays out of URLs. Version 15.0+ is documented to accept it.

For the time span: `LastHour` matches nobody else; `LastDay` (24 hourly points) matches Pi-hole's "today" closely enough and gives the chart 24 points. *Chosen: `LastDay`.*

For the merged card: a separate `technitium` row source or a new card. ADR 0072 already says how sources join (`Read` returning `dnsstats.Snapshot`, one optional connection field per product). *Chosen: third source of `dns.summary`.*

## Decision
- Integration `technitium` (category `network`, public like `pihole` and `adguard`: aggregate numbers only). Connection: `url` (sub-path kept, `InsecureTLS` allowed) and a **required** secret `{in: "header", name: "Authorization", prefix: "Bearer "}`. Help text: create a user with only *Dashboard: View*, create an API token for it; it does not expire; Technitium 15.0+.
- The package maps `status` itself: `invalid-token` → `upstream_unauthorized`; `error` whose `errorMessage` says access was denied → `missing_permission` naming *Dashboard: View* (ADR 0066); any other `error`, `2fa-required` or a missing `status` → `invalid_response`. HTTP statuses map as usual (`integration.StatusError`).
- `technitium.Read` returns `dnsstats.Snapshot{Queries: totalQueries, Blocked: totalBlocked, Share, URL}` from the same `LastDay` request. `dnssummary.sources` gains `{"technitium", "Technitium DNS", technitium.Read, …}`; the card's name becomes "DNS (Pi-hole, AdGuard Home, Technitium)". Its manifest version stays `1.0.0` (the value shape does not change, as when NZBGet joined `downloads.queue`); saved cards keep working because the new field is optional.

## Consequences
- No host change, no new security decision for the read-only cards.
- Versions before 15.0 that only take the query parameter are not supported; the docs say so.
- The stats answer is large (top lists, every dataset); a 1 MiB read cap covers it.
- One server per product in the merged card, as ADR 0072 Decision 3.
</content>
