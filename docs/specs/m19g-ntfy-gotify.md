# M19g — New integrations: ntfy & Gotify

## Goal
The user adds a connection to their ntfy and/or Gotify server and puts read-only cards on a board that list the latest notifications: the recent messages of one ntfy topic, the latest messages of a Gotify server (all apps or one).

## Scope
- In: integration `ntfy` (category `monitoring`) with connection + Test and card `ntfy.messages` (`list`, private); integration `gotify` (category `monitoring`) with connection + Test and card `gotify.messages` (`list`, private). Docs pages, catalog tiles, gallery entries, nav, README row, e2e flow, en + es texts.
- Out (explicitly deferred): publishing or deleting messages, streaming (websocket/SSE), several topics in one card (add one card per topic), attachments and click actions, a public count card.

## Upstream API
Sources: ntfy docs ("Subscribe via API": JSON stream and polling, `since`, access tokens as `Authorization: Bearer`; `/v1/health`) and Gotify's REST API (swagger: `GET /message`, `GET /application`, `GET /current/user`, client token in the `X-Gotify-Key` header). Fixtures are handcrafted from those shapes with fictional text.

| Service | Use | Request | Fields read |
|---|---|---|---|
| ntfy | Test | `GET /v1/health` | `healthy` (bool) |
| ntfy | Messages | `GET /{topic}/json?poll=1&since=<hours>h` (NDJSON) | lines with `event` = `message`: `time` (unix s), `title`, `message`, `priority` (1-5) |
| Gotify | Test | `GET /current/user` | `name` |
| Gotify | Messages | `GET /message?limit=N` or `GET /application/{id}/message?limit=N`; `GET /application` for app names | `messages[]`: `appid`, `title`, `message`, `priority`, `date`; apps: `id`, `name` |

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `ntfy.messages` | `list` | `connection`, `topic`, `hours` (1-168, default 24), `limit` (1-20, default 10) | 1 min | 3×3 | no (private card) |
| `gotify.messages` | `list` | `connection`, `appId` (optional), `limit` (1-20, default 10) | 1 min | 3×3 | no (private card) |

Decision (visibility): notification text is often sensitive (alerts, door events, codes), so both cards are private (signed-in only), and the integrations are otherwise public. No public count card: a count of messages alone has little value and the milestone stays read-only and small; it can be added later without a format change.

## Acceptance criteria
- [x] AC1: `ntfy` manifest valid and in `builtin.All()`, category `monitoring`: URL connection, an optional secret sent as the header `Authorization` with prefix `Bearer `; `ntfy.messages` is a private `list` card; every text in en and es. Test calls `GET /v1/health` (`healthy` not true or non-JSON is `invalid_response`).
- [x] AC2: `ntfy.messages` validates the topic (letters, digits, `_`, `-`, 1-64 characters) before building the URL and gives `not_configured` otherwise with no request; it reads NDJSON lines, keeps only `message` events, returns the newest `limit` first with `time` as RFC 3339, `source` = topic, level from priority (4 warning, 5 error), text as plain text cut to a safe length; passes `CheckValue`.
- [x] AC3: Through `integration.NewFetcher` the ntfy token reaches only the connection's origin as `Authorization: Bearer`, never in the URL; with no secret the fetch works with no header. Errors: `401`/`403`, `404`, `5xx` map through `StatusError`; a line that is not JSON or a body over 1 MiB is `invalid_response`; unusable options or address give `not_configured`.
- [x] AC4: `gotify` manifest valid and in `builtin.All()`, category `monitoring`: URL connection, a required secret in the header `X-Gotify-Key`; `gotify.messages` is a private `list` card; en and es texts. Test calls `GET /current/user`; a missing token gives `missing_secret` with no request.
- [x] AC5: `gotify.messages` returns the newest `limit` messages (all apps or those of `appId`) with `time` from `date`, `source` the app name (looked up from `GET /application`; left empty when that fails), level from priority (8+ error, 5-7 warning); the token is sent only as the header, never in the URL; passes `CheckValue`. Errors map as in AC3.
- [x] AC6: Messages are untrusted: markup and control characters stay plain text (no URL or HTML is produced from them), title and text are cut (title 120, text 300 characters), and at most `limit` ≤ 20 items are returned.
- [x] AC7: Docs: `docs/user/integrations/ntfy.md` and `gotify.md` with the standard header, catalog tiles, gallery entries, nav and README row; docs tests pass.
- [x] AC8: Playwright against local fake ntfy and Gotify servers: add each connection and card, see the messages; message markup stays text (no element or link); the tokens are not in `/api/config` or any URL. (The guest rule is covered by the manifest tests, as for Jackett.)

## Design notes
- Own packages `internal/integration/ntfy` and `internal/integration/gotify`, copying the small base-URL helper of jackett.
- No link is built from message data; items carry no `url`. ntfy's `click` and attachments are ignored.
- ntfy `since=<hours>h` is a duration, so only a number the manifest bounds enters the query; the topic is validated by a strict regexp and escaped with `JoinPath`.
- Gotify app names need a second request; its failure only drops `source`.

## Security considerations
Nothing new is open. Both tokens use the existing host-side header mode (ADR 0023); the packages never read or log them. Messages are rendered as plain text by the list view. Private cards are not fetched for guests (ADR 0065).

## Risks / open questions
- ntfy health does not prove the token; a bad token shows as `upstream_unauthorized` on the card (or an empty list on a public topic).
- The Gotify client token has full read access to messages; its help says to create a dedicated client.
