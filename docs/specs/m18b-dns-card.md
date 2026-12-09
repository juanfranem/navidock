# M18b — One DNS card over Pi-hole and AdGuard Home

Design: [ADR 0071](../adr/0071-merged-downloads-card.md) applies unchanged to this card (no service "kind", shared `Read` per source, one optional `connection` field per source, one warning row per failed source, an error only when all fail), on top of [ADR 0060](../adr/0060-cards-with-several-connections.md) and [ADR 0062](../adr/0062-basic-and-session-sign-in.md). [ADR 0072](../adr/0072-merged-dns-card.md) records the three points that differ: the card is public, the view is `list`, and a field names one server per product. It depends on M18a (the pattern) and M14b (the two sources).

## Goal
A user who has a Pi-hole and/or an AdGuard Home connection adds one **DNS** card. It shows the queries and blocked queries of both servers added up, the blocked share as the stat, and one row per server. When one server is down, the other is still shown.

## Scope
- In:
  - `pihole` and `adguard` export `Read(ctx, conn, env) (dnsstats.Snapshot, error)` (new helper `internal/integration/dnsstats`: `Snapshot{Queries, Blocked int64; Share float64; URL string}`), built on the requests their summary cards already send. Their own cards do not change.
  - New built-in integration `dns` (package `internal/integration/dnssummary`) with the card `dns.summary`, registered in `builtin.All()`, category `network`.
  - User docs (integration page, catalog tile, `cards.md` gallery, menu entry, screenshot), en + es texts, one Playwright test.
- Out (explicitly deferred): two servers of one product on one card (add a second card, ADR 0060); the 24-hour chart and the blocking toggle; per-client or per-domain data.

## Acceptance criteria
Each one must be verifiable by an automated test (or by the ui-verifier for visual items).
- [x] AC1 *(single cards unchanged)*: `pihole.summary` and `adguard.summary` return the same values as before (existing tests unchanged and green). Each package's `Read` returns the same queries and blocked counts as the `queries` and `blocked` items of that card's value, and the blocked share the stat shows when there is one (else computed, 0 with no queries). A missing or unusable `queries` or `blocked` number is `invalid_response`.
- [x] AC2 *(card manifest)*: `dns` is in `builtin.All()`, category `network`, with no connection, not `Private`, and one card `dns.summary` (`list`, `Stat: true`, TTL 1 min, 2×2). Its fields are optional `connection` fields `pihole` and `adguard` (naming those integrations, in this order). Every label, help and warning key exists in `en` and `es`. A card with no server chosen is refused on save with `required` on both fields.
- [x] AC3 *(merged value)*: with both servers answering from fixtures through `integration.NewFetcher`, each server gets only its own requests with only its own credential (Pi-hole session id, AdGuard Basic). Nothing goes to a server whose field is empty. The stat is the summed blocked share in `%` with one decimal (`blocked / queries`; no stat when the total queries are 0). The rows are a `Total` row (`titleKey` `total`, only when both servers answered) with the summed queries and blocked, then one row per answering server named after the product. A row's second line (`source`) is `<queries> · <blocked> · <share> %`. The value passes `CheckValue` unchanged.
- [x] AC4 *(one server down)*: a chosen server may answer 401/403, 500 or broken JSON, time out, refuse a sign-in, or have no usable secret. The value then holds the other server's row and stat, preceded by one row with `level: "warning"` and a `titleKey` (`<source>Auth` for `missing_secret` and `upstream_unauthorized`, `<source>Down` otherwise), never an upstream message. When every chosen server fails, `Fetch` returns the first one's error in field order.
- [x] AC5 *(guests)*: the card is public: a guest `GET /api/values` for a `dns.summary` card is fetched like those of its sources, and the guest config keeps its options (a server test with a temp data dir and a guest session).
- [x] AC6 *(cache and sign-in)*: the card's cache key changes when any chosen connection, its options or its secret revision changes. A `dns.summary` card and a `pihole.summary` card on the same Pi-hole connection share one session: one `POST /api/auth` for both (`httptest` counting logins), and a refused password counts once against the host's credential gate, not once per card.
- [x] AC7 *(Playwright)*: against local fake Pi-hole and AdGuard servers with both connections saved, a DNS card added through the UI shows the total and one row per server and its name in Spanish. After the fake AdGuard starts answering 500 and the value is fetched again, the Pi-hole row remains with one translated warning row for AdGuard.

## Design notes
- **Options**: `{"pihole": "<conn id>", "adguard": "<conn id>"}`. At least one must be filled (`OptionsValidator`).
- **Fetch**: as `downloadqueue`: one goroutine per chosen source, `env.HTTP = env.ClientFor(key)`, then `pkg.Read`. The host's session machinery (ADR 0062, ADR 0069) is behind that client, so no sign-in is added and the sign-in budget is shared with the single cards.
- **Rows**: `title` is the product name (`Pi-hole`, `AdGuard Home`; proper nouns, not translated), `source` (the visible second line of a `list` row; `summary` is only a tooltip) has numbers only so it needs no i18n, `url` is the server's own web interface.
- **Stat**: `blocked_sum / queries_sum`, one decimal, unit `%`.
- No config schema bump; the contract stays version 1.

## Test strategy
Go table-driven, `httptest` only. The sources' fixtures under `internal/integration/{pihole,adguard}/testdata/` are reused. AC3/AC4/AC6 run through `integration.NewFetcher` with an in-memory `SecretSource` (copy of `downloadqueue_test.go`). AC5 copies `internal/server/downloads_private_test.go` inverted. AC7 copies `web/e2e/downloads.e2e.ts`.

## Security considerations
- Nothing new in the security model: each secret is its connection's, injected by the host per connection with ADR 0060's one client per connection, bound to the connection's integration and origin. This package never sees a password, session or key and sends only the GET requests of the source cards.
- Both sources are public (aggregate numbers only, no domains or clients), so the card is public. Its rows hold only counts, product names and the server's own address.
- Pi-hole's lock-out protection is the host's, keyed by connection and origin, so the merged card adds no sign-in (AC6).
- Built-ins only (ADR 0060 Decision 7). The change touches the `security-reviewer` trigger list (outbound clients with injected secrets).

### Open security decisions
None.

## Risks / open questions
- One server per product per card (fields are per integration). Two Pi-holes need two cards.
- A partial result is cached for the 1 min TTL.
