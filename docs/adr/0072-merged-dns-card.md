# 0072 — One DNS card over Pi-hole and AdGuard Home

Status: accepted. [ADR 0071](0071-merged-downloads-card.md) applies unchanged (no service "kind", a `Read` per source, one optional `connection` field per source, a built-in integration without a connection, one warning row per failed source, an error only when all fail). First user: the `dns.summary` card ([M18b spec](../specs/m18b-dns-card.md)). Only three points differ.

## Decisions
1. **Public, not private.** `pihole` and `adguard` are public (aggregate numbers only), so `dns` is not `Private` and ADR 0060 Decision 6 leaves the card public too. Guests see it like the source cards. Rows hold counts, product names and the server's own address only.
2. **`list` view, not `progress`.** The data are totals and one row per server, not a queue. `counts` has no way to show a warning row, `list` has `level: "warning"` and `titleKey` (ADR 0045), so no change to the value contract is needed. The stat is the summed blocked share (`blocked / queries`, `%`), the same meaning as the sources' stat.
3. **One server per product.** Fields are per integration (ADR 0060), so a card takes one Pi-hole and one AdGuard Home. A second Pi-hole needs a second card. Raising this is deferred like ADR 0071's "two servers of one client".

## Consequences
- No contract, security-model or schema change. Pi-hole's session, sign-in budget and AdGuard's Basic header stay in the host and are shared per connection with the single cards, so the merged card adds no sign-in.
- A `Read` per source returns `dnsstats.Snapshot{Queries, Blocked, Share, URL}`; the source's own summary card keeps its own parser and is unchanged.

## Security notes
- Server rows carry each server's admin URL, which guests also see. The existing `pihole.summary` and `adguard.summary` cards do the same; nothing changes here.
- A partial result is cached as a success (1 min TTL), so a failing Pi-hole is retried every minute instead of on the 5-min error back-off. This cannot lock anyone out: a refused password closes the host's sign-in gate until the secret changes.
