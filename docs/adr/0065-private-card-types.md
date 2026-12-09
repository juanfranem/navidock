# 0065 — Private card types inside a public integration

Status: accepted (design for M13a1; also used by M13b2).

## Context
`Manifest.Private` (ADR 0033 Q7 = B, ADR 0045) makes every card of an integration signed-in only: guests get `sign_in_required` from `/api/values` and the card's options are removed from the guest copy of `/api/config` (ADR 0049). Frigate is private as a whole. The answers of [ADR 0061](0061-m11-m14-security-decisions.md) now need *one* card type of an otherwise public integration to be signed-in only:

- Q6 = A: Home Assistant camera entities for signed-in users only, while `homeassistant.entities` stays visible to guests.
- Q7 = A: Unraid notification texts for signed-in users only, while the array, Docker and VM cards stay visible to guests.

The image route is already write class (ADR 0047), so a guest never gets the camera picture; but without a private card type a guest would still get the card's value (the entity id and its friendly name) and the card's options.

## Options
1. **Split the card into its own private integration** (`homeassistant-camera`, `unraid-notifications`). No host change, but a second connection kind for the same server, a second secret and a second token to create: worse for users, and secrets are bound to the integration id (ADR 0023).
2. **Hide parts of the value from guests per card** (the integration returns counts for everyone and texts for signed-in users). Values are cached per key and shared by identical cards (ADR 0016), so the value would need two shapes and the fetcher a notion of the caller. Complex for one bit of policy.
3. **A `private` flag on the card spec, built-ins only.** The card is private when its integration or its card spec says so; the two places that read `Manifest.Private` read both. *Chosen.*

## Decision
- `integration.CardSpec` gains `Private bool` (JSON `private`, omitted when false). A card type is private when `Manifest.Private || CardSpec.Private`; one helper, `integration.PrivateCard(m Manifest, spec CardSpec) bool`, is the only place that decides it.
- The server uses that helper where it uses `m.Private` today: the card index of `/api/values` (`indexedCard.private`, guests get `sign_in_required`, nothing is fetched for them) and `guestConfig` (the card's options become `{}`).
- Plugins: `builtinsOnly` refuses `cards[i].private` with `unsupported_feature` (path `manifest.cards[i].private`), as it refuses `manifest.private`.
- `/api/integrations` serves the flag in the card spec; the UI needs no change (it already shows `sign_in_required` as "Sign in to see this card"). The TS manifest type gains the optional field so the card form can say "Only signed-in users see this card" under the card type (one `en`/`es` text).
- No change to actions, the image route (write class for every card, ADR 0061 Consequences) or the redaction of connections.

## Consequences
- M13a1 marks `homeassistant.camera` private; M13b2 marks `unraid.notifications` private. Other cards of both integrations stay public.
- The guest rules of a card are now read from the card spec too; a test per call site (values, guest config, plugin refusal) pins it.
- No security decision is reopened: the flag can only make a card stricter, and only built-in code can set it.
