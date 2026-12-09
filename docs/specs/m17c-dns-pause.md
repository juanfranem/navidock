# M17c — Actions: pause DNS blocking for a while

Design: [ADR 0073](../adr/0073-action-permissions.md) (answers in [#157](https://github.com/juanfranem/navidock/issues/157)), on top of [M17a](m17a-action-permissions.md), [M17b](m17b-download-actions.md) and [ADR 0043](../adr/0043-card-actions.md).

## Goal
A signed-in user can pause DNS blocking for 5 minutes, for 30 minutes or until resumed, and resume it, from the "blocked" card of Pi-hole and AdGuard Home, when the connection has "Allow actions" on and login is on.

## Scope
- In: four new action names (`pause5m`, `pause30m`, `pauseIndef`, `resumeBlocking`); an `ActOptIn` actor and `ActionSwitch` on `pihole` and `adguard`; the buttons on the gauge of `pihole.blocked` and `adguard.blocked`; `en`/`es` texts; docs; Playwright.
- Out (explicitly deferred): the merged `dns.summary` card (ADR 0072, no actions); Pi-hole v5 (the integration is v6 only, `api.php?disable=` is not used); other AdGuard switches (safe browsing, parental, filtering rules); any other Pi-hole or AdGuard write; confirmation (pausing is reversible and short or explicit).

## Acceptance criteria
- [x] AC1: **Vocabulary.** `integration.ActionNames()` ends with `pause5m`, `pause30m`, `pauseIndef`, `resumeBlocking`; the TS list mirrors it; `needsConfirm` is false for all four.
- [x] AC2: **Contract.** `GET /api/integrations` has `connection.actionSwitch: true` for `pihole` and `adguard` besides the download clients; no other built-in gains it; `pihole.blocked` and `adguard.blocked` have an `ActOptIn` actor.
- [x] AC3: **Targets.** Both `blocked` card types offer the single target `blocking` with the four actions whenever the card has a last value, and nothing without one; other card types of the two integrations (summary, activity) offer nothing.
- [x] AC4: **Pi-hole upstream.** The four actions send one `POST api/dns/blocking` (sub-path kept) with `Content-Type: application/json` and body `{"blocking":false,"timer":300}`, `{"blocking":false,"timer":1800}`, `{"blocking":false,"timer":null}` and `{"blocking":true,"timer":null}`. Exact method, path and body are asserted; a non-2xx answer is the usual error; a target or action not offered sends nothing.
- [x] AC5: **AdGuard Home upstream.** The four actions send one `POST control/protection` with JSON `{"enabled":false,"duration":300000}`, `{"enabled":false,"duration":1800000}`, `{"enabled":false}` and `{"enabled":true}`; the Basic header is the host's only. Asserted exactly.
- [x] AC6: **Gates.** For both cards: switch off, login off, or no session, nothing reaches the fake upstream and `actions` is absent in `/api/values`; a target or action not offered (including `pauseAll`, `delete`) is `action_not_allowed` with zero upstream requests.
- [x] AC7: **UI.** With `actions` in the values the gauge shows "Pause 5 min", "Pause 30 min", "Pause until resumed" and "Resume blocking" buttons; none without `actions`; no confirmation dialog; while blocking is off the existing "Blocking off" / "Protection off" warning level of the value is the state shown. (Vitest on the action list, Playwright with the real binary like `download-actions.e2e.ts`.)
- [x] AC8: **Texts and docs.** `en`/`es` have the button labels and the help and `actions.error` texts used; the "only reads" help texts of the two connections say they also pause blocking when actions are allowed; key parity passes; the Pi-hole and AdGuard Home pages explain the actions under "Key permissions" and `docs/user/integrations.md` lists the family; `make docs-validate` passes.

## Design notes
- Names: `pause5m`, `pause30m`, `pauseIndef`, `resumeBlocking` (the plain `resume` of M17b means "resume a download"; a separate name keeps each integration from having to guess). One name per duration, as the roadmap says; the durations are fixed server side, the browser sends only a name.
- Pi-hole: `POST /api/dns/blocking` of the v6 API with the session the host holds (`X-FTL-SID`, same client as reads). The doc: `blocking` boolean, `timer` seconds or null. AdGuard Home: `POST /control/protection`, `enabled` boolean and `duration` in milliseconds (only with `enabled: false`) from its OpenAPI.
- The target is always `blocking`; there is no id from the upstream.
- The existing gauge value already says blocking is off (`blockedOff`, level warning), so no remaining-time number is added.
- Policy `ActOptIn`; the route, audit lines and rate limit are M17a's.

## Security considerations
- All questions are answered by ADR 0073: Q1 switch, Q2 signed-in only, Q3 no destructive action (pausing blocking loses no data and is reversible), Q5 confirmation list (not included).
- Honest effect: blocking off means ads and trackers (and anything on the blocklists, including malicious domains) resolve for every device of the network until it ends or someone resumes it. That is why it needs the switch, login and a signed-in user, and why the docs say so.
- The browser can only name one of four actions on one target; durations and the request body are built in Go. No user text goes upstream.
- Secrets stay with the host (Pi-hole session, AdGuard Basic). Pi-hole's refused-login gate still applies: the action goes through the same host client.
- Needs the `security-reviewer` agent (a new write path to user services).

## Open security decisions
None.

## Risks / open questions
- Pi-hole v5 is not supported by the integration at all, so it is not supported here either.
- Pi-hole's `dns/blocking` write needs an account allowed to change settings; an app password has that reach (documented).
