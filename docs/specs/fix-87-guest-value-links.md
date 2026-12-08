# Fix #87 — Guests get card values without links to the connection

## Goal
With login on and the guest view enabled, a guest still sees integration cards (titles, counts, states), but the values no longer reveal the connection address through links or the Unraid host-name fallback. Maintainer answer: #87 = A ([ADR 0050](../adr/0050-guest-value-links.md)).

## Scope
- In: `GET /api/values` for callers without write access, for cards with a connection.
- Out: link cards, cards without a connection, private cards (already hidden, ADR 0045), any UI change.

## Acceptance criteria
- [x] AC1: `guestValue` removes every `url` whose host is the connection's host, on any port and scheme, compared like `integration.Origin` (case, trailing dot, IPv6), at any depth; other links stay (`TestGuestValue`).
- [x] AC2: `guestValue` replaces any text that is exactly the connection's host, and a stat label or value equal to it, with the connection's name; numbers and other fields are unchanged; the input value is not modified (`TestGuestValue`).
- [x] AC3: through `/api/values`, a guest gets the card's items without links to the connection host while a signed-in caller gets them unchanged (`TestValuesGuestLinks`).

## Design notes
`internal/server/values_guest.go`: `guestValue(v, origin, name)` decodes `Data` with `UseNumber`, walks it, and encodes it again. `indexCard` keeps the connection name in `indexedCard`. `valuesHandler` applies it when `canWrite` refuses and the card has a connection.

## Security considerations
Implements the maintainer's answer to #87; no new decision. The cached result is shared by all callers, so the rewrite works on a copy.

## Risks / open questions
None for this fix.
</content>
</invoke>
