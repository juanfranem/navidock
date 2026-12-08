# Fix #87 — Guests get card values without links to the connection

## Goal
With login on and the guest view enabled, a guest still sees integration cards (titles, counts, states), but the values no longer reveal the connection address through links or the Unraid host-name fallback. Maintainer answer: #87 = A ([ADR 0050](../adr/0050-guest-value-links.md)).

## Scope
- In: `GET /api/values` for callers without write access, for cards with a connection.
- Out: link cards, cards without a connection, private cards (already hidden, ADR 0045), any UI change.

## Acceptance criteria
- [x] AC1: `guestValue` removes every `url` whose host is the connection's host (any port and scheme, compared like `integration.Origin`), a LAN host, or a host that cannot be normalised, at any depth; public links stay (`TestGuestValue`).
- [x] AC2: in display text and the stat, the connection's host as a whole token (optional port) becomes the connection's name and LAN IPv4 addresses become `…`; ids, keys and numbers are unchanged; undecodable data becomes `{}`; the input value is not modified (`TestGuestValue`).
- [x] AC3: through `/api/values`, a guest gets the card's items without links to the connection host while a signed-in caller gets them unchanged (`TestValuesGuestLinks`).

## Design notes
`internal/server/values_guest.go`: `guestValue(v, origin, name)` decodes `Data` with `UseNumber`, walks it, and encodes it again. `indexCard` keeps the connection name in `indexedCard`. `valuesHandler` applies it when `canWrite` refuses and the card has a connection.

## Security considerations
Implements the maintainer's answer to #87. Dropping LAN links and masking LAN IPs in text goes slightly beyond the issue's wording; it follows from security review of the first version (the same server under another name) and is recorded in ADR 0050. The cached result is shared by all callers, so the rewrite works on a copy.

## Risks / open questions
None for this fix.
