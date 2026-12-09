# 0073 — Action permissions: an "Allow actions" switch per connection

Status: accepted. The security rules were answered by the maintainer in [#157](https://github.com/juanfranem/navidock/issues/157) ("A A A B A"); this ADR records them and the design that implements them. It extends [ADR 0043](0043-card-actions.md) (card actions) and does not reopen it. First built in M17a ([spec](../specs/m17a-action-permissions.md)); used by M17b–e.

## Context

Card actions exist for two integrations (ADR 0043): Home Assistant (`ActWrite`: anyone while login is off, signed-in users while it is on) and Unraid (`ActSignedIn`: signed-in users, only while login is on). One route (`POST /api/cards/{cardId}/action`), a closed action vocabulary, a per-card rate limit, an audit line, and `actions` on each `GET /api/values` entry so the UI only draws what the caller may do.

M17 adds actions to four more families: download clients (M17b), DNS blockers (M17c), Seerr (M17d), Docker and Portainer (M17e). Their connections exist today as read-only: a user who typed an admin key to see a queue did not agree to buttons that change it. Prior art: Homarr gives each integration a separate "Interact" permission, apart from "Use", before its widgets may change anything ([Homarr integrations](https://homarr.dev/docs/management/integrations/)).

## The maintainer's answers (#157)

|     | Question                                           | Answer                                                                                                                                                  |
| --- | -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Q1  | A switch per connection?                           | **A.** A new "Allow actions" switch on each connection, **off by default**, only for the new families. Home Assistant and Unraid keep working as today. |
| Q2  | Who may use the new actions?                       | **A.** Like Unraid: only signed-in users, and only while login is on. With login off there are no buttons.                                              |
| Q3  | Destructive actions?                               | **A.** None that lose data: pause/resume, pause/resume DNS blocking, approve/decline, start/stop/restart. No delete of torrents, files or requests.     |
| Q4  | Containers through the Docker socket proxy (M17e)? | **B.** Portainer, and also Docker when the user enables `POST` on a socket proxy used only by NaviDock. The docs warn what `POST` opens.                |
| Q5  | Seerr approve/decline (M17d)?                      | **A.** Allowed under the Q1/Q2 rules, with a confirmation for decline.                                                                                  |

## Decision 1 — Where the switch lives: a field on the stored connection

Options:

1. **`connections[].allowActions` (boolean, left out when false) in `config.json`.** _Chosen._ Same place and same pattern as `insecureTls`: one more per-connection choice, edited in the connection dialog, exported and imported with the document.
2. **Inside the connection's `options`.** Options are validated against the integration's own fields and passed to the integration; a host rule would then depend on a field the integration declares and could read.
3. **A global setting, or a switch per card.** A global switch does not match Q1 ("on each connection"). A per-card switch would have to be set again on every card and says nothing about the key the action is sent with.

The field is a schema change, so `config.CurrentVersion` goes 13 → 14 with an empty migration (every v13 document is a valid v14 document), and `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows. `allowActions: true` is only valid on a connection of a built-in integration that offers the switch (Decision 2); elsewhere it is `invalid_format`, as `insecureTls` is where the spec does not allow it. So the field can never suggest that it gates Home Assistant or Unraid.

The switch is not part of the secret binding and not part of the value cache key: it changes neither where the secret goes nor what a fetch returns. It is not passed to integrations (`integration.Connection` does not get it); the host keeps it in its card index next to the resolved card.

## Decision 2 — How an integration says it needs the switch: a third `ActionPolicy`

Options:

1. **A new policy value `ActOptIn`** next to `ActWrite` and `ActSignedIn`: login on, a signed-in user, **and** the card's connection has the switch on. _Chosen._ The policy is already the one place that says who may act on an integration; the new rule is "Unraid's rule plus the switch", so it is one more value and one more check in the same function.
2. **A separate flag** (`NeedsSwitch() bool`, or a manifest field). It could be combined with `ActWrite` ("anyone while login is off, with the switch on"), a combination Q2 = A rules out. A flag that allows a state nobody asked for is a way to get it wrong.
3. **Per-action or per-card-type policy.** Nothing in M17b–e needs two rules inside one integration.

```go
// ActOptIn needs login on, a signed-in user and the "Allow actions"
// switch of the card's connection (ADR 0073, #157 Q1 = A, Q2 = A).
ActOptIn
```

- The registry tells the UI: `ConnectionSpec.ActionSwitch` (`"actionSwitch"` in `GET /api/integrations`) is set by the registry, like `Testable`, when a **built-in** integration's implementation is an `Actor` with `ActOptIn`. A manifest cannot declare it, so a plugin cannot get the switch or act (ADR 0043 Decision 2 stands).
- `NewRegistry` refuses a built-in whose actor is `ActOptIn` but whose manifest has no `Connection`: an opt-in action without a switch to gate it cannot be registered.
- An `ActOptIn` card with no single `Card.Connection` (the cards with several connections of ADR 0060, e.g. `downloads.queue`) has no switch to read, so it offers no actions. ADR 0071 already keeps pause/resume on the single-client cards. Actions on several connections would need a target → connection link and are left to the milestone that needs them.
- All M17b–e actors use `ActOptIn`. Home Assistant stays `ActWrite` and Unraid `ActSignedIn`; neither reads the switch.

## Decision 3 — Server enforcement

The handler of ADR 0043 Decision 3 keeps its order. Step 4 (policy) gains one case and one new step follows it:

Step 4. `ActOptIn`: `403 login_required` when login is off; `401` when it is on and the request has no signed-in user (guests included). Same answers as `ActSignedIn`, so a guest learns nothing about the switch.
Step 4b. `ActOptIn` only: the card's connection has `allowActions` false, or the card has no single connection → **`403 actions_disabled`**. Nothing is sent upstream and the card's action budget is not used.

The same check runs where `actions` is added to a `GET /api/values` entry and to an action's `result`: for an `ActOptIn` card it is left out unless login is on, the caller is signed in and the switch is on. So the UI draws no buttons, and a request made by hand is refused by the route.

The card index is rebuilt when the document is saved, so turning the switch off stops actions from the next request on, with no restart.

Guests (ADR 0049): `allowActions` is left out of the document a guest gets, like `insecureTls`.

## Decision 4 — Audit log

- The `card action` line of ADR 0043 gains `connection` (the connection id, `-` for a card without one). `actions_disabled` refusals are logged with `result: "actions_disabled"`, at most one line per card per second (the existing refusal limiter), because their `target` is text the client chose.
- A saved document that changes a connection's `allowActions` (on or off, also by adding a connection with it on or by an import) logs one `connection actions` line per changed connection: `connection`, `integration`, `allowed`, `user`, `via`, `ip`. So the log says who opened the switch, not only who pressed a button.
- Neither line carries the secret, the upstream URL or an upstream body.

## Decision 5 — Confirmation is a property of the action name

Options:

1. **One list in the host UI of the action names that ask first** (`stop`, `restart` today; `decline` when M17d adds it), read through `needsConfirm(action)`, with one shared confirmation dialog that any view can use. _Chosen._ This is ADR 0043 Decision 1 ("each name has a fixed UI treatment") made into one list instead of an `if` inside `StatusView`.
2. **The server marks actions** (`actions: {id: [{name, confirm}]}`). Changes the values contract for something that is the same for every card.
3. **The server asks for it** (a `confirm: true` field in the request). A confirmation is a guard against a mis-click, not a security control (ADR 0043 Decision 5); a script would send the field anyway.

The dialog keeps the texts of ADR 0043: `actions.confirm.<action>` with the row name, plus the optional manifest note `<card type>.confirm.<action>`.

## Decision 6 — What each family may add (Q3, Q4, Q5)

Recorded here so M17b–e do not ask again:

- **Allowed actions (Q3 = A):** pause/resume a download or the queue; pause/resume DNS blocking; approve/decline a Seerr request; start/stop/restart a container. **No action that deletes** a torrent, a file, a request or a container. A new action name is an additive change to the host vocabulary (Go list, TS list, `en`/`es` labels), made by the milestone that needs it. The request body stays `{target, action}`: an action with a choice (pause DNS for 5 or 30 minutes) is one name per choice, never a free value from the browser.
- **M17d (Q5 = A):** `decline` is in the confirmation list.
- **M17e (Q4 = B):** Portainer, and Docker through the socket proxy. NaviDock sends the start/stop/restart `POST`; it works only when the user has enabled `POST` on the proxy. The Docker docs page must say, next to the switch, that `POST` lets anything that can reach the proxy create and change containers, so the proxy must be reachable by NaviDock alone. A proxy without `POST` answers the action with an error and nothing else changes. The Docker connection has no secret, so the switch and the signed-in rule are the only gates on NaviDock's side.

## Consequences

- After an upgrade nothing changes for anyone: Home Assistant and Unraid act as before, and every existing connection of the new families has the switch off.
- Any signed-in user may turn the switch on (NaviDock has no roles; editing connections is the write class). While login is off anyone who reaches NaviDock can set it, but no opt-in action runs until login is on, and from then on only for signed-in users. The `connection actions` log line and the visible switch in the connection dialog are how the owner sees it. An imported document carries its switches with it; importing is a write-class operation and is logged the same way.
- An older build refuses a v14 document (it reads versions up to 13), as with every schema bump.
- M17a ships no visible change by itself: no built-in is `ActOptIn` until M17b. Its tests use a fake actor.
- Cards with several connections cannot act yet (Decision 2). The contract leaves room: a later `ActionTarget` field naming the connection would let the host check that connection's switch.

## Addendum — switches set while login was off (issue #165)

Decided by the maintainer in #165: A. Anyone who can open NaviDock while login is off can turn "Allow actions" on or import a document with it on. So when login goes from off to on (`PUT /api/auth/settings` creating the first admin or re-enabling), the server switches **every** connection's `allowActions` off in one config save (`clearActionSwitches`, same write lock as `PUT /api/config`) and logs one `connection actions` line per connection that had it on (`allowed=false reason=login_on`). The rule is "clear all", not "clear those set while off": the server cannot tell who set a switch. on→on, off→off and on→off keep the switches. Imports while login is off need no extra path: the next off→on clears them. Under the config write lock the switches are cleared and saved first, then login is turned on; if the save fails the request fails (500) with login still off, and if enabling fails the previous document is put back (a failed restore is logged as an error). Writes re-check write access after taking the lock, so a save whose gate passed while login was off cannot land after login is on. The audit lines name the admin who turned login on. The UI shows no notice; the user docs describe it.
