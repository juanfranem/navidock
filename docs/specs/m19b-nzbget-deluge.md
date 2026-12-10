# M19b — NZBGet and Deluge

Builds on [ADR 0062](../adr/0062-basic-and-session-sign-in.md) (host-side Basic sign-in, as Transmission), [ADR 0071](../adr/0071-merged-downloads-card.md) (merged downloads card: one field and one `Read` per client) and [ADR 0024](../adr/0024-media-views.md) (`progress` view). Deluge: [ADR 0082](../adr/0082-session-json-rpc-password-list.md) (a password-only JSON-RPC login on the ADR 0081 session options). Security answers relied on: issue #180 = A (Deluge sign-in), [ADR 0061](../adr/0061-m11-m14-security-decisions.md) Q9 = A (user name + password over HTTP Basic).

## Goal
A user with an NZBGet server adds an **NZBGet: queue** card (the downloads in its queue with progress, state, time left and the current download speed) and can also pick the NZBGet connection in the merged **Downloads** card.

## Scope
- In: integration `nzbget` (`internal/integration/nzbget`, card `nzbget.queue`, `progress` view, private, Basic secret like Transmission); exported `Read` for the merged card; NZBGet as the fourth client of `downloads.queue`; user docs, i18n `en` + `es`, one Playwright flow.
- Out (explicitly deferred):
  - Pause/resume actions (M17b's scope; the shared action code takes a client-specific request per action, not trivially reusable here). NZBGet items therefore carry no `id`.
  - Upload speed (NZBGet does not upload), history, per-item links.

## Acceptance criteria
- [x] AC1 *(manifest)*: `nzbget` is in `builtin.All()` (category `downloads`), is `Private`, is a `ConnectionTester`, and its connection is a URL plus a `username` with an optional Basic secret (`InsecureTLS`). Card `nzbget.queue`: `progress`, `Stat: true`, TTL 30 s, 2×2, fields `connection` and `limit` (1–50, default 10). `en` and `es` have the same keys.
- [x] AC2 *(value)*: from the fixtures (`status`, `listgroups`, handcrafted from the [NZBGet API](https://nzbget.com/documentation/api/)) the card lists the queue ranked by `downloads.Rank`, cut to `limit`; `progress` is the percent downloaded (file size minus remaining, over file size, both without `PausedSizeMB`, the held-back par2 files, as NZBGet's web UI does; none when that leaves no size), `state` maps the NZBGet status (`DOWNLOADING`, `UNPACKING`… active; `QUEUED`, `PP_QUEUED` queued; `PAUSED` paused; `PP_FINISHED` done; unknown none; everything queued/downloading is `paused` while `DownloadPaused`), the `eta` of an active download is its remaining size (without `PausedSizeMB`) over `DownloadRate`, capped at 10 years, none when the rate is 0. The stat is `DownloadRate` formatted by `downloads.Speed`. The value passes `CheckValue` unchanged.
- [x] AC3 *(requests and credential)*: only `POST <address>/jsonrpc` (sub-path kept) with methods `status` and `listgroups`; the host adds `Authorization: Basic` for the saved user and password to that origin only; a wrong password is refused once and nothing more is sent; no secret sends no header. `TestConnection` sends one `status` and passes only for a real answer.
- [x] AC4 *(bad answers)*: an HTTP `429`/`5xx`/`404`, a body over the cap, non-JSON, a JSON-RPC `error`, a missing `result` or a `result` of the wrong type is mapped to the usual codes (`upstream_rate_limited`, `upstream_status`, `invalid_response`), never an upstream message.
- [x] AC5 *(merged card)*: `downloads.queue` has a fourth optional field `nzbget` (after `sabnzbd`), its rows start their subtitle with `NZBGet`, its upload counts as none, and its failure row has `nzbgetDown` / `nzbgetAuth` texts in `en` and `es`; the card name lists NZBGet. A guest still gets nothing.
- [x] AC6 *(docs)*: tile in `docs/user/integrations.md`, page `docs/user/integrations/nzbget.md`, gallery entry in `docs/user/cards.md`, `zensical.toml` nav, category test; docs tests and the site build pass.
- [x] AC7 *(Playwright)*: against a local fake NZBGet, add the card through the UI and see its rows and speed.

### Deluge (M19b2)
Decision (issue #180, answer A): the host signs in to Deluge's Web UI with `POST /json` `auth.login`; see ADR 0082. Reuses ADR 0081 `login.success` and `expiredBody`; adds only `login.array`.

- [x] AC8 *(host)*: `login.array` (json, needs `nest`, no `user`) makes the login body `{"id":"1","method":"auth.login","params":["<password>"]}`; the manifest check refuses it on a form body, without `nest` and with a `user`; `result: false` closes the gate (one login, nothing more sent); `error.code` 1 on a data call signs in once and repeats once.
- [x] AC9 *(manifest)*: `deluge` is in `builtin.All()` (category `downloads`), `Private`, a `ConnectionTester`; its connection is a URL plus a session password (no user, `InsecureTLS`; not optional: Deluge always has one, so no secret is `missing_secret`). Card `deluge.torrents`: `progress`, `Stat: true`, TTL 30 s, 2×2, fields `connection`, `show` (downloading/all) and `limit`. `en` and `es` have the same keys.
- [x] AC10 *(value)*: from the fixture of `web.update_ui` (handcrafted from the Deluge JSON-RPC docs) the card lists torrents ranked by `downloads.Rank`; `progress` is Deluge's percent, `state` maps `Downloading`/`Allocating`/`Checking`/`Moving` active, `Queued` queued, `Paused` paused, `Error` error, `Seeding` done (Deluge has no `Finished` state; hidden under "downloading"); `eta` is Deluge's seconds from now for an active torrent (none for 0 or over 10 years); the stat is `stats.download_rate` through `downloads.Speed`; `connected: false` is `invalid_response`.
- [x] AC11 *(requests and credential)*: only `POST <address>/json` (sub-path kept) with `auth.login` (by the host) and `web.update_ui`; the password reaches that origin only; a wrong password is refused once and nothing more is sent; no secret is `missing_secret` and sends nothing. `TestConnection` sends one `web.update_ui`.
- [x] AC12 *(bad answers)*: `429`/`5xx`/`404`, a body over the cap, non-JSON, an `error` member, a missing `result` or a wrong type map to the usual codes, never an upstream message.
- [x] AC13 *(merged card)*: `downloads.queue` has a fifth optional field `deluge` (after `nzbget`), rows start their subtitle with `Deluge`, upload from `stats.upload_rate`, failure texts `delugeDown` / `delugeAuth` in `en` and `es`; the card name lists Deluge. A guest gets nothing.
- [x] AC14 *(docs)*: tile in `docs/user/integrations.md`, page `docs/user/integrations/deluge.md`, gallery entry in `docs/user/cards.md`, `zensical.toml` nav, category test, screenshot; docs tests and the site build pass.
- [x] AC15 *(Playwright)*: against a local fake Deluge, add the card through the UI and see its rows and speed.

## Design notes
- Copy `internal/integration/transmission` (Basic, JSON POST via `env.HTTP`, one `call` helper); the answer is JSON-RPC 1.1: `{"version":"1.1","result":…}` or `{"version":"1.1","error":{…}}`.
- `listgroups` is sent with `params: [0]` (no log lines). Sizes come as `FileSizeMB` / `RemainingSizeMB`.
- Merged card: the field cap (ADR 0060) is 5; this makes 4. Deluge is the fifth (the cap).
- No config schema bump.

## Test strategy
Go table tests with an `httptest` fake NZBGet (Basic check, JSON-RPC dispatch) through `integration.NewFetcher`; fixtures in `internal/integration/nzbget/testdata/`. Merged card: extend `downloadqueue_test.go`. Playwright with a `node:http` fake as in `transmission-sabnzbd.e2e.ts`.

## Security considerations
Nothing new for NZBGet: the password is the connection's Basic secret, sent only to its origin by the host; this package never sees it (Q9 = A). Deluge: password is the session secret, signed in by the host (ADR 0082), same rules as ADR 0062.

### Open security decisions
None (issue #180 answered A).

## Risks / open questions
- NZBGet's default credentials are well known; the docs tell users to change them.
