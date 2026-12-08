# 0025 — Jellyfin integration: authentication header, endpoints and user data

Status: accepted. Security choices come from [ADR 0019](0019-m4-security-decisions.md) (#35); the mechanism is [ADR 0023](0023-integration-connections-and-secrets.md).

## Context
M5 adds three Jellyfin cards (latest, now playing, libraries) sharing one connection: the server URL typed by the user (LAN, often plain http, sometimes behind a reverse proxy with a sub-path such as `https://media.example.com/jellyfin`) and an API key created in Jellyfin's dashboard. Facts from the primary sources (OpenAPI 12.4.0 at [api.jellyfin.org](https://api.jellyfin.org/), the [Jellyfin API authorization notes](https://gist.github.com/nielsvanvelzen/ea047d9028f676185832e51ffaf12a6f) by a core developer, and the server's [`AuthorizationContext.cs`](https://github.com/jellyfin/jellyfin/blob/master/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs)):
- The preferred credential is `Authorization: MediaBrowser Token="<key>"`; the notes say values "must be wrapped in double quotes" (the current parser also accepts them unquoted).
- `X-Emby-Token`, `X-MediaBrowser-Token`, `X-Emby-Authorization` and `api_key` are legacy, gated by `EnableLegacyAuthorization`, and unsupported from Jellyfin 12.0. The `ApiKey` query parameter still works but is discouraged (keys end up in proxy logs).
- API keys are not tied to a user and act with administrator rights; Jellyfin has no read-only keys.
- `GET /Items` documents `userId` as "required when not using an API key"; `GET /Items/Latest` needs a user to resolve, `GET /Sessions` and `GET /System/Info` work with a key alone.

## Decision 1 — Send the key in the documented `Authorization` form, with an additive `suffix`
Options:
1. **`SecretSpec.Suffix`** (header only, ≤ 32 printable ASCII, like `Prefix`): Jellyfin declares `{in: "header", name: "Authorization", prefix: "MediaBrowser Token=\"", suffix: "\""}`. The host sends `prefix + value + suffix`. *Chosen*: it follows the documented format, and the change is ~15 lines in the M4d2 injector and manifest checks (contract stays 1, field omitted when empty).
2. **Unquoted `MediaBrowser Token=<key>`** with the existing `prefix`. No host change and accepted by today's parser, but outside the documented format; a stricter parser would silently break every Jellyfin card.
3. **`X-Emby-Token` header or `ApiKey` query parameter.** The first is removed in Jellyfin 12; the second puts the key in URLs and logs.

Binding and injection are unchanged (ADR 0023: only to the bound integration + origin, every redirect hop re-checked). Because Jellyfin keys are hexadecimal, the quote cannot be broken out of; the host still refuses secret values with control characters (the transport rejects them in headers anyway).

## Decision 2 — No Jellyfin user: server-wide queries with the API key
Options:
1. **Server-wide queries** that need no user: latest = `GET /Items?recursive=true&sortBy=DateCreated&sortOrder=Descending&includeItemTypes=…&isMissing=false&fields=DateCreated&limit=N`; now playing = `GET /Sessions?activeWithinSeconds=960`; libraries = `GET /Library/MediaFolders` + one `GET /Items?parentId=…&limit=0` count per library. *Chosen.*
2. **A user name on the connection**, resolved through `GET /Users` on every fetch, then `/Items/Latest?userId=` (Jellyfin's own grouped "latest" row, parental controls applied). One more request per fetch and one more field to get wrong; the dashboard owner already sees everything with an admin key.
3. **Log in as a user** (`/Users/AuthenticateByName`) and keep a user token. A stored password and a session to refresh — a new security decision for little gain.

Consequences: "latest" is not grouped by series (several new episodes of one show appear as several rows); the card has a `kind` select (all, movies, episodes, albums) to keep it readable. Parental controls do not apply; the help text says the card shows the whole server.

## Decision 3 — Now playing hides user names unless the card asks for them
Now playing lists sessions of every user. Dashboards are often visible to guests (ADR 0013 Q1) or shown on a wall tablet. The `jellyfin.nowPlaying` card has a boolean `showUsers` option, **default off**: off → subtitle is the client name ("Jellyfin Web", "Android TV"); on → "user · device". Device names can contain a person's name, so they are shown only with `showUsers` on.
(M5b: the card type is spelled `jellyfin.now-playing`, since card names are lowercase with hyphens per ADR 0014; with `showUsers` off the names are left out of the value, not only hidden.)

## Decision 4 — Paths, links and compatibility
- The connection URL may carry a sub-path; requests are `base + "/Items"` etc. with the trailing slash trimmed and any query or fragment of the URL ignored. The secret binding stays per origin (ADR 0019 Q4): two Jellyfin paths on one origin are the same server.
- Item links open Jellyfin's web client: `{base}/web/#/details?id={Id}&serverId={ServerId}`, only when `Id` is 32 hex digits or a UUID.
- Fixtures follow the OpenAPI 12.4.0 schemas (`BaseItemDtoQueryResult`, `SessionInfoDto`, `SystemInfo`); the endpoints and fields used exist unchanged since Jellyfin 10.9. Unknown fields are ignored.
- `TestConnection` = `GET /System/Info` (cheap, needs a valid key).
- No artwork: posters would need the browser to load images from the Jellyfin URL or NaviDock to proxy them, which is an open security question (roadmap M5).

## Consequences
- One host change (Decision 1) touches the secret injector, so M5a gets a `security-reviewer` pass.
- The key's administrator power is the user's choice; NaviDock only ever sends `GET` requests to Jellyfin, which tests assert.
