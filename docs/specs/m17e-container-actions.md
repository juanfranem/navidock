# M17e — Actions: start, stop and restart containers (Portainer and Docker)

Design: [ADR 0073](../adr/0073-action-permissions.md) (answers in [#157](https://github.com/juanfranem/navidock/issues/157), Q4 = B), on top of [M17a](m17a-action-permissions.md), [M17b](m17b-download-actions.md), [M17c](m17c-dns-pause.md), [M17d](m17d-seerr-actions.md) and [ADR 0043](../adr/0043-card-actions.md).

## Goal
A signed-in user can start, stop or restart a container from the "Portainer: containers" and "Docker: containers" cards, when the connection has "Allow actions" on and login is on. Stop and restart ask for confirmation first.

## Scope
- In: an `ActOptIn` actor and `ActionSwitch` on `portainer` and `docker`; the container id kept on the rows of the two container cards (the row still never shows it); `start`, `stop`, `restart` by state; docs (the Docker page warns about `POST`); `en`/`es` texts; Playwright.
- Out (explicitly deferred): pause/unpause, kill, remove, create, exec, logs; the `portainer.environments` card; Kubernetes environments; acting on containers by name.

## Acceptance criteria
- [x] AC1: **Contract.** `GET /api/integrations` has `connection.actionSwitch: true` for `docker` and `portainer`; `docker.containers` and `portainer.containers` have an `ActOptIn` actor, `portainer.environments` offers nothing.
- [x] AC2: **Targets.** The rows of the last value keep their container id (12–64 hex); running and unhealthy/restarting rows offer `stop` and `restart`, stopped rows (exited, created) offer `start`; paused, dead and unknown rows, rows without a valid id and other cards offer nothing.
- [x] AC3: **Portainer upstream.** `start`/`stop`/`restart` send one `POST api/endpoints/{environment}/docker/containers/{id}/{verb}` (sub-path kept, host's `X-API-Key`, empty body); the environment comes from the saved card options; an id that is not 12–64 hex, or an action not offered, sends nothing; 204 and 304 are success, other non-2xx the usual error.
- [x] AC4: **Docker upstream.** The same three verbs send one `POST containers/{id}/{verb}` under the proxy URL (sub-path kept, no credentials); 204 and 304 are success; a 403 is `missing_permission` naming `ALLOW_START / ALLOW_STOP / ALLOW_RESTARTS (or POST)` (the proxy refuses writes); nothing is sent for an invalid id or action.
- [x] AC5: **Gates.** Switch off, login off or no session: nothing reaches the fake upstream and `actions` is absent in `/api/values`; a container not in the card's last value or an action not offered (`pause`, `delete`) is `action_not_allowed` with zero upstream requests (through the real server, both integrations).
- [x] AC6: **Texts and docs.** `en`/`es` help text of the two connections mentions the actions; the Docker page recommends `POST=0` plus `ALLOW_START`/`ALLOW_STOP`/`ALLOW_RESTARTS` (note `ALLOW_RESTARTS` also allows kill) and explains that `POST=1`, the fallback, lets anything that reaches it create and change containers and must be used by NaviDock alone; the Portainer page explains the actions; `docs/user/integrations.md` lists them; docs validation passes.
- [x] AC7: **UI.** With `actions` in the values the status rows of a container card show the buttons of their state; stop/restart open the shared confirmation dialog, start acts at once (Playwright with the real binary against a fake Portainer, like `seerr-actions.e2e.ts`).

## Design notes
- The `status` view already shows `start`/`stop`/`restart` buttons and the confirm dialog (M7d, ADR 0073 Decision 5); no new UI mechanism.
- Target = Docker container Id (hex), never the name. Both integrations clear `Row.ID` today; they now keep it.
- Docker's stop waits up to 10 s for the container, so both actors declare an `ActionDeadline` of 30 s like Unraid.
- Policy `ActOptIn`; route, audit lines and rate limit are M17a's. Q4 = B: Docker acts only through a proxy that allows the writes. Chosen reading of Q4 = B (narrowest permission that works): recommend `POST=0` plus Tecnativa's `ALLOW_START=1`, `ALLOW_STOP=1`, `ALLOW_RESTARTS=1`; `POST=1` stays a documented fallback for other proxies. A `removing` container maps to `unknown`, so it offers no Start.

## Security considerations
- ADR 0073 answers Q1 (switch), Q2 (signed-in only), Q4 = B (Docker needs the proxy's `POST`, documented) and Q5 (confirmation of stop/restart).
- The browser names one container id the card showed and one of three verbs; the upstream path is built in Go from a validated hex id, an integer environment and a fixed verb.
- Container ids are now in the values guests can read; they are not secret (Unraid already does the same) and give no access without the signed-in action route.
- Needs the `security-reviewer` agent (a new write path to a user service).

## Open security decisions
None.

## Risks / open questions
- A Portainer token acts with its user's rights (already documented); a `POST`-enabled socket proxy can create and change containers: documented loudly on the Docker page.
