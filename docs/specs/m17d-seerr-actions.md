# M17d — Actions: approve or decline Seerr requests

Design: [ADR 0073](../adr/0073-action-permissions.md) (answers in [#157](https://github.com/juanfranem/navidock/issues/157), Q5 = A), on top of [M17a](m17a-action-permissions.md), [M17b](m17b-download-actions.md), [M17c](m17c-dns-pause.md) and [ADR 0043](../adr/0043-card-actions.md).

## Goal
A signed-in user can approve or decline a pending media request from the "Seerr: recent requests" card of Seerr, Jellyseerr and Overseerr, when the connection has "Allow actions" on and login is on. Declining asks for confirmation first.

## Scope
- In: two new action names (`approve`, `decline`); an `ActOptIn` actor and `ActionSwitch` on `seerr`; a request `id` on the items of `list` values (checked by the host, shown by no one); buttons on the rows of `seerr.recent` that are still pending; `decline` joins the confirmation list; `en`/`es` texts; docs; Playwright.
- Out (explicitly deferred): the `seerr.requests` counts card; approving or declining already decided requests; retrying a request, deleting it, or changing its 4K/quality/server options; any other Seerr write.

## Acceptance criteria
- [ ] AC1: **Vocabulary.** `integration.ActionNames()` ends with `approve`, `decline`; the TS list mirrors it; `needsConfirm` is true for `decline` only.
- [ ] AC2: **List ids and contract.** `list` items may carry an `id` kept only in the form of `StatusIDPattern` (else dropped), in the Go check and the TS reader (shared cases); `GET /api/integrations` has `connection.actionSwitch: true` for `seerr` and `seerr.recent` has an `ActOptIn` actor.
- [ ] AC3: **Targets.** `seerr.recent` puts the Seerr request id on each item still pending (status 1) and offers `approve` and `decline` for exactly those ids from its last value; decided requests (the "all" filter), items without a valid id and other card types (`seerr.requests`) offer nothing.
- [ ] AC4: **Upstream.** `approve` sends one `POST api/v1/request/{id}/approve` and `decline` one `POST api/v1/request/{id}/decline` (sub-path kept, the host's `X-Api-Key` only, no body from the browser). A target that is not a positive integer, or an action not offered, sends nothing; a non-2xx answer is the usual error. Asserted exactly.
- [ ] AC5: **Gates.** Switch off, login off, or no session: nothing reaches the fake upstream and `actions` is absent in `/api/values`; a target not in the card's last value, or an action not offered (`delete`, `pause`), is `action_not_allowed` with zero upstream requests.
- [ ] AC6: **UI.** With `actions` in the values the pending rows show "Approve" and "Decline" buttons, none without `actions`; "Approve" acts at once, "Decline" opens the shared confirmation dialog with the title and only the confirm button sends it. (Vitest on the list reader and confirm list, Playwright with the real binary like `dns-actions.e2e.ts`.)
- [ ] AC7: **Texts and docs.** `en`/`es` have the labels, the `actions.confirm.decline` question and the connection's help text (it also approves and declines when actions are allowed); key parity passes; the Seerr page explains the actions under "Key permissions" and `docs/user/integrations.md` lists the family; `make docs-validate` passes.

## Design notes
- Names `approve` and `decline`; the target is the Seerr request id (not the TMDB id of the title), taken from `GET /api/v1/request`.
- The `list` view gains an optional `id`, the same pattern as `progress` and `status` items (M17b). The row never shows it.
- Only `status == 1` (pending) requests get an id, so the "all" filter shows buttons only on pending rows. After an action the card shows the action's result when ready, otherwise the next poll; the host already refetches the value.
- Confirmation: `decline` is added to the one list the UI already has (ADR 0073 Decision 5); `ActionConfirm` is reused with `actions.confirm.decline`.
- Policy `ActOptIn`; the route, audit lines and rate limit are M17a's.

## Security considerations
- All questions are answered by ADR 0073: Q1 switch, Q2 signed-in only, Q3 no destructive action beyond what Seerr can undo (a declined request can be re-requested), Q5 confirmation list (decline).
- The browser names one request id and one of two actions; the URL is built in Go from a validated positive integer and a fixed path, no user text goes upstream. Secrets stay with the host (`X-Api-Key`).
- Needs the `security-reviewer` agent (a new write path to a user service).

## Open security decisions
None.

## Risks / open questions
- The API key belongs to the application (admin), so approvals are recorded in Seerr as made by the admin account, not by the NaviDock user. Documented.
