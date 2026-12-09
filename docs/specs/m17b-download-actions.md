# M17b — Actions: pause/resume downloads

Design: [ADR 0073](../adr/0073-action-permissions.md) (answers in [#157](https://github.com/juanfranem/navidock/issues/157)), on top of [M17a](m17a-action-permissions.md) and [ADR 0043](../adr/0043-card-actions.md).

## Goal
A signed-in user can pause and resume one torrent or download, or the whole queue, from the qBittorrent, Transmission and SABnzbd cards, when the connection has "Allow actions" on and login is on.

## Scope
- In: four new action names (`pause`, `resume`, `pauseAll`, `resumeAll`); an `ActOptIn` actor and `ActionSwitch` on the three integrations; an item `id` in their card values; the buttons on the single-client cards; `en`/`es` texts; docs; Playwright.
- Out (explicitly deferred): the merged `downloads.queue` card (no actions, no ids in its rows); delete/remove, priority, recheck, force start (Q3: nothing that loses data); confirmation (pause/resume are reversible); other families (M17c–e).

## Acceptance criteria
- [ ] AC1: **Vocabulary.** `integration.ActionNames()` ends with `pause`, `resume`, `pauseAll`, `resumeAll`; the TS list mirrors it; `needsConfirm` is false for all four (existing unit tests updated).
- [ ] AC2: **Contract.** `GET /api/integrations` has `connection.actionSwitch: true` for `qbittorrent`, `transmission` and `sabnzbd` and no other built-in gains it; their items carry `id` (qBittorrent hash, Transmission `hashString`, SABnzbd `nzo_id`); the merged `downloads.queue` rows carry none.
- [ ] AC3: **Targets.** `Actions` lists, from the last value only, a row's id with `pause` when its state is active or queued and `resume` when paused (SABnzbd rows offer nothing while the whole queue is paused); ids not matching the strict id format are dropped; target `queue` offers `pauseAll` and `resumeAll` whenever the card has a last value. Card types of other integrations offer nothing.
- [ ] AC4: **qBittorrent upstream.** `pause`/`resume` send one `POST api/v2/torrents/stop|start` (the names are chosen by the version the server answers on `app/webapiVersion`: `pause`/`resume` below 2.11, `stop`/`start` from it) with form body `hashes=<hash>`; `pauseAll`/`resumeAll` the same with `hashes=all`. Exact method, path and body are asserted.
- [ ] AC5: **Transmission upstream.** `pause`/`resume` send `POST` RPC `torrent-stop`/`torrent-start` with `{"ids":["<hashString>"]}`; `pauseAll`/`resumeAll` the same without `ids` (all torrents). The 409 session handshake is handled as for reads; a non-`success` result is `invalid_response`.
- [ ] AC6: **SABnzbd upstream.** `pause`/`resume` send `GET api?mode=queue&name=pause|resume&value=<nzo_id>&output=json`; `pauseAll`/`resumeAll` send `GET api?mode=pause|resume&output=json`. `{"status":false}` is an error; the API key is added by the host only.
- [ ] AC7: **Gates.** For each of the three cards: switch off, login off, or no session → nothing reaches the fake upstream and `actions` is absent in `/api/values`; an id or action not offered by the last value → `action_not_allowed` with zero upstream requests.
- [ ] AC8: **UI.** With `actions` in the values, rows of the progress view show a pause or resume button and the card shows "Pause all" / "Resume all"; no buttons without `actions`; no confirmation dialog; the merged queue card never shows them. (Vitest on the view, Playwright with the real binary or mocks, like `unraid-actions.e2e.ts`.)
- [ ] AC9: **Texts and docs.** `en`/`es` have the button labels and `actions.error` texts used; key parity passes; each of the three integration pages has an "Actions" section and `docs/user/integrations.md` lists the family; `make docs-validate` passes.

## Design notes
- `downloads.Item` gets `ID string json:"id,omitempty"`; the three `Read`s fill it; `downloadqueue` copies fields by name so it drops it. A shared `downloads.Actions(items, last)` builds targets from a value, parameterised by the id format, so the three actors differ only in `Act`.
- Strict id formats: qBittorrent and Transmission, 40 hex (v1) or 64 hex (v2) lower/upper; SABnzbd `^SABnzbd_nzo_[A-Za-z0-9_]{1,64}$`. Ids are also checked in `Act` before any request and sent only as a form value, an RPC JSON value or an escaped query value, never put in a path.
- The qBittorrent version is read with `GET api/v2/app/webapiVersion` in `Act` (one request, no cache) and parsed as `major.minor`; anything unparsable is an `invalid_response` and nothing else is sent (see Risks).
- Policy `ActOptIn`; the route, audit lines and rate limit are M17a's.

## Security considerations
- All questions are answered by ADR 0073: Q1 switch, Q2 signed-in only, Q3 no destructive actions (nothing here deletes or removes), Q5 confirmation list (pause/resume are not in it).
- Targets are never user text upstream: the route only runs a target that the last served value offered, and each `Act` re-checks the format; the browser cannot name an upstream operation, only one of four names.
- Whole-queue actions affect every item of the client; they are allowed by the same switch and do not need confirmation (reversible).
- Secrets and sessions stay with the host (qBittorrent session cookie, Transmission Basic, SABnzbd `apikey`); the passwords help texts that say "only reads" are updated to say "reads, and pauses or resumes when actions are allowed".
- Needs the `security-reviewer` agent (a new write path to user services).

## Open security decisions
None.

## Risks / open questions
- qBittorrent renamed `pause`/`resume` to `stop`/`start` in WebUI API 2.11 (v5.0) and removed the old ones; hence the version probe. A guess would be wrong for one of the two generations, so a failed probe is an `invalid_response` error and nothing else is sent.
- Transmission RPC accepts `ids` as hashStrings (documented).
