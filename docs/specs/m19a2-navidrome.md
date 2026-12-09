# M19a2 — Navidrome

## Goal
The user connects a Navidrome server (Subsonic API) and adds cards for what is playing now, library counts and the newest albums.

## Scope
- In: integration `navidrome` (category `media`), connection (URL + user name + password), cards `navidrome.now-playing` (`getNowPlaying`, `progress` view, user names opt-in), `navidrome.library` (`counts`: artists, albums, songs from `getScanStatus` and `getAlbumList2`/`getArtists`), `navidrome.recent` (`list`, `getAlbumList2?type=newest`). Docs, i18n en+es, e2e, screenshots.
- Out: cover art, playback control, other Subsonic servers as a tested target.

## Acceptance criteria
Blocked: not started until the open security question below is answered.
- [ ] AC1: Connection test (`ping`) works and maps Subsonic errors (code 40/41 wrong credentials, 70 not found) onto integration errors.
- [ ] AC2: `navidrome.now-playing` shows entries, user names left out unless `showUsers`.
- [ ] AC3: `navidrome.library` shows artist, album and song counts.
- [ ] AC4: `navidrome.recent` lists the newest albums.
- [ ] AC5: Fetch through `integration.NewFetcher` sends the auth the chosen way; no secret gives `missing_secret` and no request.
- [ ] AC6: Docs page, tile, i18n en+es, e2e flow, screenshots.

## Design notes
Subsonic auth is `u=<user>&t=md5(password+salt)&s=<salt>&v=1.16.1&c=navidock&f=json`, with a fresh salt per request. The salt and token depend on the password, and the host injects a secret as-is (header, query, session sign-in via POST, `address`). None of the existing modes can build `t` and `s`. `Fetch` must never see the secret (new-integration skill, section 4).

## Security considerations
Open question (needs the maintainer): how does the password become a Subsonic token?

- **A. New host-side secret mode `In: "subsonic"` (built-ins only, like `session`/`address`).** The secret is the password, `UserField` names the user field; the host adds `u`, `t`, `s` (crypto/rand salt, 16 bytes hex, md5 only because the protocol demands it) to every request to the connection's origin. The integration never sees the password and the password never goes on the wire. Cost: a small change in the host (`SecretSpec`, fetcher, validation, ADR 0062 addendum).
- **B. Legacy `p=enc:<hex>` or `p=<password>` via the existing `In: "query"` mode.** No host change, user in options. The password (reversible) travels in every URL, so it lands in proxy and server logs. Navidrome accepts it but it is the weaker option.
- **C. The integration reads the password through a new `Env` accessor and builds the token itself.** Breaks the rule "the integration never reads the secret"; every future built-in could then read secrets. Not recommended.

Recommendation: **A**. It keeps the secret in the host, avoids the password in URLs, and the change is contained (one more `In` value for built-ins).

## Risks / open questions
- Maintainer decision above (issue labelled `needs-maintainer` to be opened by the calling session).
- Newer Navidrome versions may offer API keys (OpenSubsonic `apiKey`), which would work with the existing `In: "query"` mode; not verified, and not a replacement for password logins.
