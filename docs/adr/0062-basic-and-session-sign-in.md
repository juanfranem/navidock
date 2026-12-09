# 0062 — Host-side sign-in: HTTP Basic and login-then-session

Status: accepted (architecture). The security answers come from [ADR 0061](0061-m11-m14-security-decisions.md) Q9 = A and Q10 = A ([#110](https://github.com/juanfranem/navidock/issues/110)). One point is still open for the maintainer, see "Open question". First users: [M14a](../specs/m14a-downloads.md).

## Context

Until now a connection's secret is a key the host puts into a header or a query parameter of every request to the bound origin ([ADR 0023](0023-integration-connections-and-secrets.md)). M14 adds services that sign in another way:

| Service | How it signs in | Source |
|---|---|---|
| Transmission (M14a) | HTTP Basic, optional. Also a CSRF token: a request without `X-Transmission-Session-Id` gets `409` with the token in that response header, and is sent again with it. | [rpc-spec](https://github.com/transmission/transmission/blob/main/docs/rpc-spec.md) |
| qBittorrent (M14a) | `POST /api/v2/auth/login` with form fields `username` and `password`. The answer sets a cookie: `SID` up to 5.1, `QBT_SID_<port>` from 5.2 ("reuse the name the server returns"). Before 5.2 a wrong password is `200` without a cookie; from 5.2 it is `401`. Too many failures ban the caller's IP (`403`). A request without a valid session is `403`. `Referer` or `Origin` should equal the host. | [WebUI API](https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-(qBittorrent-5.0)), [`webapplication.cpp`](https://github.com/qbittorrent/qBittorrent/blob/master/src/webui/webapplication.cpp) |
| qBittorrent 5.2+ | Also one API key (`qbt_` + 28 characters) sent as `Authorization: Bearer`. No login, no CSRF check; a wrong key is `401`. | [API key authentication](https://github.com/qbittorrent/qBittorrent/wiki/API-Key-Authentication-(%E2%89%A5v5.2.0)) |
| SABnzbd (M14a) | `apikey` query parameter. Already covered by ADR 0023. | [API](https://sabnzbd.org/wiki/configuration/4.5/api) |
| Pi-hole v6 (M14b) | `POST /api/auth` with JSON `{"password": …}`. The answer is JSON with `session.sid`, sent back as header `X-FTL-SID`. Sessions are limited in number and freed by `DELETE /api/auth`; logins are rate limited (`429`). | [auth](https://docs.pi-hole.net/api/auth/) |
| AdGuard Home (M14b), Glances, Uptime Kuma (M14e) | HTTP Basic (to be confirmed from their docs in those milestones; Uptime Kuma's metrics take a key as the Basic password with an empty user name). | — |

ADR 0061 allows both ways and fixes the limits: the user name is a normal connection field, the password is the secret, the host builds what is sent, only to the connection's origin; a session is kept in memory only, never on disk, never sent to the browser, and renewed when it expires. Integration code never sees the password, as with keys today. Plugins do not get either way.

What is left to design: how a manifest declares it, where sessions live, what stops a wrong password from hammering a service, and how tests prove the limits.

## Decision 1 — Declared in the manifest, run by the host

Options:

1. **Two new `SecretSpec.in` values, `basic` and `session`, with the login described as data.** One host component reads the description and does everything. *Chosen.*
2. **A Go hook in the integration** (`Login(ctx, client, password)`). Shortest to write, but the integration then holds the password and the session, which ADR 0061 rules out, and each integration would repeat the security-critical part.
3. **Host code per service** (a `signin/qbittorrent.go` inside the host). Keeps the password in the host, but every new service adds new security-critical code to review instead of a few lines of data.

Shape (JSON names; additive, the contract stays version 1):

```json
"secret": {"labelKey": "…", "in": "basic", "userField": "username", "optional": true}
```

```json
"secret": {
  "labelKey": "…", "in": "session", "userField": "username", "optional": true,
  "session": {
    "login":   {"path": "/api/v2/auth/login", "body": "form", "user": "username", "password": "password"},
    "value":   {"from": "cookie", "names": ["SID", "QBT_SID_*"]},
    "send":    {"in": "cookie"},
    "expired": [403],
    "referer": true
  }
}
```

- `userField` (basic, session): key of a `text` field of the same connection. It may be left out or empty: the user name is then empty (Pi-hole has none; Uptime Kuma wants an empty one). `name`, `prefix` and `suffix` are refused for both kinds.
- **`basic`**: the host sends `Authorization: Basic base64(user ":" password)` (UTF-8, [RFC 7617](https://www.rfc-editor.org/rfc/rfc7617)). A user name with `:` or a control character is refused when the connection is saved (`invalid_format`) and nothing is sent for it.
- **`session.login`**: always `POST`, to the connection's typed URL plus `path` (so a sub-path such as `/qbittorrent` is kept). `path` starts with `/`, has no `.`/`..` segment, query or fragment, and is at most 128 printable ASCII characters. `body` is `form` or `json`; `user` and `password` are the parameter (or JSON member) names. The password is only ever in the body, never in the URL.
- **`session.value`**: where the session is in the login answer. `cookie`: the first `Set-Cookie` whose name is in `names` (exact, or a prefix ending in `*`). `json`: an [RFC 6901](https://www.rfc-editor.org/rfc/rfc6901) `pointer` to a text. Login worked only if the status is `200` or `204` **and** a value was found, 1–512 bytes without control characters, spaces, `;` or `,`. This covers qBittorrent before 5.2, which answers `200` to a wrong password.
- **`session.send`**: `cookie` (under the name the server gave) or `header` with a `name` that follows the secret header rules.
- **`session.expired`**: statuses, out of `401` and `403`, that mean "sign in again" on a request that carried the session.
- **`session.referer`**: the host sets `Referer` and `Origin` to the connection's origin on the login and on session requests (qBittorrent asks for it).
- `optional` works as today (ADR 0045): with no secret saved nothing is sent and no login is made. qBittorrent and Transmission can run without a password on a trusted network.

Only what a milestone's services need is built in that milestone. M14a builds `basic`, and `session` with `body: form`, `from: cookie`, `send: cookie`. `body: json`, `from: json`, `send: header` and a `logout` request (Pi-hole's session limit) are fixed here so the shape does not change, and are built with Pi-hole in M14b; until then the manifest check refuses them.

## Decision 2 — Sessions live in the fetcher's memory

- **Where.** A map in `integration.Fetcher`, nowhere else: not in `secrets.json`, not in the cache key, not in any value, log or API answer.
- **Key.** Integration id, connection id, origin, `insecureTls`, secret revision and a hash of the connection's options (the user name and the URL's path are options). Any change to one of them is another key, so the old session can no longer be reached. It is dropped at once when the server next tells the fetcher which connections exist (the call that already prunes the value cache after a config or secret write), after one hour without use, and at restart.
- **One login at a time.** One login per key is in flight; other fetches of that connection wait for it (inside their own deadline) and share its result.
- **Expiry.** When a request that carried the session gets a status in `expired`, the host drops that session (only if it is still the same one), signs in once and sends the request again once, only when it can be sent again (`GET`/`HEAD`, or a body that can be rebuilt). If the second answer is also "expired", it goes to the integration as it is. The host signs in at most once a minute per key, so a service that accepts the login but refuses the session cannot cause a login loop.
- **Fixation.** A session value is taken only from the answer to a login the host itself just sent to the bound origin. `Set-Cookie` on any other answer is ignored (the clients have no cookie jar) and removed before the integration sees the answer. Cookie attributes (`Domain`, `Path`) are ignored: the origin rule below is the only one.

## Decision 3 — A wrong password is tried rarely (the credential gate)

Cards refresh every 30 s and a failed fetch is retried after 5 minutes (ADR 0016). That alone would send a wrong password 12 times an hour per card; qBittorrent bans an address after a handful of failures (5 tries and one hour in a default install, to be confirmed when the fixtures are written), and AdGuard Home has a similar limit.

Options: rely on the cache back-off; never retry until the secret changes; a schedule per connection. A password can become right without being typed again (the ban ends, the user fixes it on the service), so "never" is wrong, and the cache back-off is per card, not per connection. *Chosen: a gate per session key, for `basic` and `session` alike; as first written a schedule of waits, in review of M14a1 changed to "never until the secret changes or a Test signs in", because the user can say when the password is fixed by pressing Test.*

- A **refusal** is: a login answered `401` or `403`, a login answered `200`/`204` without a session value, or a `401` to a request that carried the Basic header.
- After a refusal the gate closes for that key until the secret changes (a new revision is a new key), a Test signs in with the saved password, or the process restarts: the card does not try that password again, however long it waits, and keeps showing `upstream_unauthorized` without touching the network. (Decision taken in review of M14a1: the first schedule of 5 minutes, 30 minutes and 6 hours still sent a wrong password 3 times in the first hour and 4 a day, with nothing changed on either side; the fix is "fix the password and press Test".)
- A success opens the gate and clears the count. A new secret, user name or address is a new key with an open gate.
- A login answered `429` closes the gate for `Retry-After` (at least 5 minutes, at most 1 hour) with `upstream_rate_limited`; a forced Test does not open that wait. Network errors, timeouts and `5xx` are not refusals; the usual card back-off applies, and while the minute between logins runs another card on the key shows the same error, not a wrong password.
- The gate is in memory. A restart forgets it and allows one more try: a known gap.

## Decision 4 — Where the password and the session may go

- **Origin.** As ADR 0023 Decision 2: the Basic header and the session are added by a round tripper, per request and per redirect hop, only when the request's origin equals the origin the secret is bound to. The binding itself is unchanged (integration, source, origin, `insecureTls`, revision).
- **Login address.** Built by the host from the stored connection URL and the manifest's constant `path`; its origin is computed again and must equal the bound origin, or nothing is sent. It goes through the same outbound client as the fetch, so link-local and metadata addresses stay refused and certificate checks follow the connection.
- **Redirects.** The login is sent below the redirect logic: a `3xx` answer to it is a failed login (`invalid_response`) and is never followed. On other requests the existing rule stays (ADR 0018): leaving the first host or going from https to http drops every header but three, `Cookie` and `Authorization` included.
- **Plain http.** Allowed with the form's warning, as for keys (ADR 0019 Q4.1 = a). The text says "password" for these kinds. Basic sends the password on every request; a session sends it once per login.
- **Out of reach of the integration.** `resp.Request` is the integration's own request, as today. The login answer never reaches it. The echo check of ADR 0023 (a value that contains the secret is `invalid_value`) also looks for the Basic credential in base64 and for the session value.
- **Logs and errors.** A sign-in failure reaches the card as a code and a status only. Error texts carry no header, body or cookie. Nothing in this path logs a request.

## Decision 5 — The Test button

`ConnectionTester` is unchanged; the fetcher runs it with the same transports.

- **Typed secret (not saved yet).** The host signs in with it, runs the check and throws the session away. It never fills or reads the session map and never opens a closed gate of the saved secret.
- **Saved secret.** Uses the stored session. If the gate is closed, the click forces one try and its result updates the gate, so a user who fixed the password on the service is not kept waiting for hours.
- **Budget.** One refusal budget per bound origin, shared by the cards' sign-ins and every Test, typed or saved: at most 4 logins per origin may end without a success (a refusal, or a Test whose login was a `429`, a `5xx`, a network error or a session the service then refused) within a sliding window of 2 hours: a slot is free again 2 hours after it was taken, never all at once. A login that works clears it, but for a Test only a login that this very Test sent and the service accepted: a Test that reused a stored session clears nothing. This stays under qBittorrent's default ban threshold of 5, whose counter clears only on a success or when the ban ends. The slot is taken under the budget's lock before the login is sent and given back only when the login worked (for a card, also when it ended in something that is not a refusal), so Tests in parallel cannot pass it, and a forced Test does not exceed it. Origins with nothing left in the window are forgotten. When the budget is spent the Test answers `upstream_rate_limited` ("too many wrong passwords, wait") without sending; cards send nothing either. Refusals are remembered per credential (the session key): a success clears only the refusals of that same credential, never another service's on the same origin, while the limit of 4 stays per origin. For Basic only a 2xx proves the password; any other non-refusal answer gives the probe's slot back. Requests already in flight when a verified password is changed on the service may each be refused once before the gate closes, so "nothing more is sent after a refusal" is about requests started afterwards.
- **Forced Test.** A forced Test opens a refusal gate, never the gate of a `429`, and still waits a minute after a login that worked.

## Decision 6 — Transmission's `409` handshake stays in the integration

Options: a generic "copy this answer header into the next request" rule in the host, or a few lines in the Transmission package. The token is a CSRF guard, not a credential: anyone who can reach the port gets it without signing in, and no other service in the roadmap has such a step. *Chosen: the integration handles it.* On `409` it reads `X-Transmission-Session-Id` and sends the request again once with it; the host adds the Basic header to both. The token is not kept between fetches: one extra small round trip every 30 s is cheaper than state that must follow connection edits.

## Decision 7 — Built-ins only

- `in: "basic"`, `in: "session"`, `userField` and `session` are *built-ins only* in the plugin reference. The plugin loader (`builtinsOnly` in `internal/plugin/package.go`) refuses a package that sets any of them with `unsupported_feature` at its path; the reference test that walks every built-ins-only key covers the new ones.
- Second line: the fetcher never binds a `basic` or `session` secret for an integration that has a source (every plugin has one, ADR 0023 #75). A plugin that got past the loader would get `missing_secret` and send nothing.
- Giving plugins either way needs a new maintainer decision (ADR 0061, Consequences).

## Threats and their tests

All tests use `httptest` servers; none touches the network.

| Threat | Rule | Test |
|---|---|---|
| SSRF through the login address | Login URL = stored URL + constant path, same origin, same outbound client | A manifest with a bad `path` (`..`, query, absolute URL) fails the check. A connection to a link-local address is `blocked_address` and its server sees no login. |
| Password replayed to another address | Binding to (integration, source, origin, `insecureTls`) | Point a saved connection at a second server: that server gets no login, no cookie, no `Authorization`; the card is `missing_secret`. Same for a config import and for turning `insecureTls` on. |
| Password or session leaked by a redirect | Login never followed; attach per hop by origin | The login answers `302` to a second server: it sees nothing, the card fails. A data request redirected to a second server arrives there without `Cookie` or `Authorization`. |
| Session fixation | Value only from the host's own login answer | The server sets another `SID` on a data answer: the next request still carries the login's value, and the integration's response has no `Set-Cookie`. A login answer with a malformed value is `invalid_response`. |
| Stale session after a change | Key holds revision, options, origin | Replace the secret, edit the user name, remove the connection: the next request signs in again or sends nothing; the old value is never sent again. |
| Hammering or lock-out | Permanent gate after a refusal, one login at a time, one login a minute, shared budget | With a fake clock: 20 fetches against a refusing server make 1 login and no later fetch makes another until the secret is typed again. 10 fetches at once with no session make 1 login. A server that always answers "expired" gets 1 login a minute. 8 Tests at once send at most 4 logins; a Test on a stored session does not give the budget back. |
| Leak through values, errors or logs | Echo check; code-only errors | A server that echoes the password, the Basic header or the session in its JSON gives `invalid_value`. With the log captured, a failed login and a failed fetch contain neither the password nor the session; `/api/values` and the Test answer hold a code and a status only. |
| A plugin asking for the password | Decision 7 | Loader refusal per key; a fake sourced integration with `in: "session"` sends nothing. |

## Consequences

- `SecretSpec` gains `userField` and `session`; `in` gains two values. The browser's manifest reader must accept them or the whole connection is dropped. The connection form needs no new control: the user name is an ordinary field, the password is the secret box.
- The fetcher holds two small maps (sessions, gates), bounded by the number of connections. No new dependency.
- A session survives between fetches although each fetch still builds its own client.
- Known gaps: a restart allows one more try with a wrong password; a host name that later resolves to another machine gets the password, as it gets a key today; on plain http anyone on the path can read the password or supply a session.
- The budget is per origin, not per user name: revisit it before a service with several accounts per address uses `session`.
- Pi-hole (M14b) needs the `json`, `header` and `logout` parts built, not designed.

## Open question (maintainer)

**qBittorrent API key.** From 5.2 a user can paste an API key instead of the account password. It is safer (no password stored, no login, no ban risk) and it travels the way ADR 0019 already allows (`Authorization: Bearer` to the bound origin). But one connection has one secret box, and ADR 0061 Q10 only speaks of the password.

- **A (recommended).** One box, "Password or API key". A new optional member `session.key` = `{"prefix": "qbt_", "header": "Authorization", "valuePrefix": "Bearer "}`: a secret that starts with the prefix is sent as that header and no login is made. A password that happens to start with `qbt_` would not work; the help text says so.
- **B.** Password only, as Q10 reads. Works on every version; the account password is stored even where a key exists.
- **C.** API key only. No session sign-in for qBittorrent at all, but 5.1 and older (still shipped by stable distributions) are not supported.

M14a1 can ship as B and gain A later without a format change.

## Addendum (M19a2) — `in: "subsonic"`, decided by the maintainer in #167: A

Navidrome speaks the Subsonic API, where every request carries `u` (user name), `s` (a salt) and `t` = md5(password + salt) with a new salt each time. No existing mode can build that, so `in` gains a fourth host-side value:

- **What the host does.** For a request to the connection's own origin, `subsonicTransport` (`internal/integration/signin_subsonic.go`) adds `u` from the `userField` connection field, `s` = 8 bytes from `crypto/rand` as 16 hex characters, new for every request, and `t` = hex md5(password + `s`). md5 is used only because the protocol demands it. Any `u`, `s` or `t` the integration wrote is replaced.
- **What stays true.** The integration never sees the password, and the password never goes on the wire (only the token and the salt do). Requests to another origin, redirect hops included, carry none of the three; the response's `Request` points at the integration's own request. The binding rules are those of `basic` (origin, integration, source, `insecureTls`): a secret saved elsewhere gives `missing_secret` and no request.
- **Rules.** Built-ins only (the loader refuses `in: "subsonic"` like `basic`/`session`, and a sourced integration gets `missing_secret`). `userField` is required; `name`, `prefix`, `suffix`, `optional` and `session` are refused. The integration maps Subsonic errors 40/41 to `upstream_unauthorized` itself.
- **Gate and budget (review of PR #186).** `subsonic` gets the same protection as `basic` and `session`: the credential gate and the refusal budget of Decision 5 (4 wrong passwords per origin per 2 hours, shared with the other modes, spent by Test too). Subsonic answers a wrong password with HTTP 200 and an error in the body, so the transport reads the start of a 200 answer (up to 4 KiB; a bigger body is data only if it starts, after optional whitespace, with `{"subsonic-response"`, so an HTML login page of a proxy proves nothing) and counts `status: "failed"` with error code 40 or 41 (or an HTTP 401) as a refusal. A refusal closes the gate: the password is not sent again until the secret changes or a Test with it signs in. `status: "ok"` proves the password; any other failure code proves nothing and gives the slot back. A typed-secret Test is limited like the other modes.
- **Known gap.** Subsonic servers do not remember the salts they have seen, so the token is not one-time. Anyone who captures one `u`/`s`/`t` over plain http can reuse it, for any request, until the password changes. The password cannot be recovered from it except by guessing. Use https.
- Tests: `internal/integration/signin_subsonic_test.go`, `signin_subsonic_gate_test.go`, `signin_subsonic_plugin_test.go`.
