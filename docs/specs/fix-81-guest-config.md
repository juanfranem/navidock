# Fix #81 — Guests get /api/config without connection URLs

## Goal
With login on and the guest view enabled, a guest can still see the dashboard layout, titles and links, but no longer learns the address and options of each connection or the options of cards from private integrations (Frigate cameras and objects). Maintainer answer: #81 = A ([ADR 0049](../adr/0049-guest-config-redaction.md)).

## Scope
- In: `GET`/`HEAD /api/config` for callers without write access; its ETag.
- Out (explicitly deferred): options of non-private integration cards (kept, answer A); values served by `/api/values` (unchanged); any UI change.

## Acceptance criteria
- [x] AC1: login off and signed-in callers get the stored document byte for byte, with the stored ETag (`TestConfigForGuests/login off`, `/signed in`).
- [x] AC2: for a guest, every connection keeps `id`, `integration` and `name`, has `options: {}` and no `insecureTls`; the URL appears nowhere in the body (`TestConfigForGuests/guest, *`).
- [x] AC3: for a guest, cards of a private integration have `options: {}`; cards of other integrations and link cards keep their options; boards and section titles are unchanged (`TestConfigForGuests`).
- [x] AC4: the guest response has `Cache-Control: no-store` and an ETag different from the stored one; `HEAD` sends the same ETag and no body (`TestConfigForGuests`).
- [x] AC5: the redacted document is never saved: a guest `PUT` is 401 and a writer `PUT` with the guest ETag is 412; the stored document is unchanged (`TestGuestConfigIsNeverSaved`).
- [x] AC6: e2e: a guest's `/api/config` contains neither the Frigate address nor the camera name, the connection is `{id, integration, name, options: {}}`, and the guest dashboard still shows the section title and the "Sign in to see this card" cards (`frigate.e2e.ts`).
- [x] AC7: the guest copy carries `X-NaviDock-Redacted: 1` (full copies do not); the real gate decides: no cookie → redacted, valid session → full, proxy header from the trusted proxy → full, from another peer → redacted (`TestConfigForGuestsRealGate`).
- [x] AC8: the UI never edits, overwrites, imports or exports from a redacted copy, and asks for the session again (once) when one arrives while it thinks it may edit (Vitest `config.spec`, `editor.spec`, `state.spec`; e2e "a page that still thinks it is signed in never edits the guest copy").

## Design notes
`internal/server/config_guest.go`: `guestConfig(body, registry)` decodes the stored document, blanks connection options and `insecureTls` and the options of cards whose installed integration is `Private`, encodes it like the store (indented) and returns it with ETag `"guest-<sha256[:16]>"`. `configHandler` calls it when `canWrite` refuses the request.

## Security considerations
Implements the maintainer's answer to #81; no new decision. The distinct ETag stops a stale guest copy from being saved over the real document after signing in.

## Risks / open questions
None for this fix.
