# 0069 — Session sign-in: JSON login, header session and logout

Addendum: [ADR 0083](0083-session-authorization-header.md) lets a built-in manifest opt in to `Authorization` as the session header.

Status: accepted (design for [M14b1](../specs/m14b1-pihole.md)). Completes ADR 0062 (host-side sign-in: HTTP Basic and login-then-session, the M14a design) Decision 1, which fixed the names `body: json`, `from: json`, `send: header` and "a logout request" for Pi-hole and left them to be built in M14b. Nothing in ADR 0062 is reopened: sessions in memory only, the credential gate, origin binding, Test rules and "built-ins only" apply unchanged. Security answer relied on: [ADR 0061](0061-m11-m14-security-decisions.md) Q10 = A (Pi-hole v6 may sign in with the saved password on the bound origin; the session stays in memory and is renewed when it expires).

## Context
Pi-hole v6 signs in with `POST /api/auth` and a JSON body `{"password": "…"}`; the answer is JSON with the session id at `session.sid`, sent back as the header `X-FTL-SID` (also accepted: query `sid`, cookie `sid` + `X-FTL-CSRF`). An expired or unknown session is `401`. The number of sessions is capped and the docs ask clients to free them with `DELETE /api/auth` ([Pi-hole API: auth](https://docs.pi-hole.net/api/auth/)). ADR 0062 gives the names but no logout shape.

## Options (logout)
1. **No logout**: rely on Pi-hole ending idle sessions. Simplest, but every secret edit, address edit, idle hour and Test with a typed password leaves one live session behind until Pi-hole's timeout, and the cap is shared with the user's own browsers.
2. **Best-effort logout when the host drops a session it may still be holding**. One request, no retries, never blocks a fetch. *Chosen.*
3. Option 2 plus a logout of every session at shutdown. Delays shutdown for a network call per connection, for sessions that expire on their own anyway.

## Decision
The `session` object of a secret spec gains no new member besides `logout`; the deferred values are now accepted by the manifest check:

```json
"session": {
  "login":   {"path": "/api/auth", "body": "json", "password": "password"},
  "value":   {"from": "json", "pointer": "/session/sid"},
  "send":    {"in": "header", "name": "X-FTL-SID"},
  "expired": [401],
  "logout":  {"path": "/api/auth"}
}
```

- **`login.body: "json"`**: the host sends `Content-Type: application/json` and a JSON object built with `encoding/json`: member `password` (the name in `login.password`) = the secret, and member `user` (the name in `login.user`) = the user name only when the secret spec has a `userField`. `login.user` is required with a `userField` and must be absent without one (the same rule now applies to `form`). Nothing else is ever in the body.
- **`value.from: "json"`**: the login answer is read up to 64 KiB and parsed as JSON; `pointer` is an [RFC 6901](https://www.rfc-editor.org/rfc/rfc6901) pointer, 2–128 printable ASCII characters starting with `/`. The value it names must be a JSON string that passes ADR 0062's session value rules (1–512 bytes, no control characters, spaces, `;` or `,`). Missing, `null`, a non-string or a broken body means "no value": with status `200`/`204` that is a refusal for the credential gate (as qBittorrent's `200` without a cookie). `names` is refused with `from: json`, `pointer` with `from: cookie`.
- **`send.in: "header"`**: `name` follows the existing secret header-name rules (ADR 0023); the host sets it on every request to the bound origin, replacing any header of that name the integration set. `Cookie`, `Authorization`, `Host` and `Content-Length` are refused as names.
- **`logout`**: `{"path"}` with the login path rules (starts with `/`, no `.`/`..` segment, query or fragment, ≤ 128 printable ASCII). The request is always `DELETE <connection URL><path>`, carries the session the `send` way, goes through the connection's base transport (outbound rules, TLS choice) with redirects never followed and a 5 s timeout. Its answer is closed unread; it is never retried, never counted by the gate and never seen by the integration.
- **When a logout is sent**: when the host drops a session that the service may still hold: the session key disappears or changes (secret replaced, user name, address or `insecureTls` edited, connection removed; noticed at the existing `Retain` pruning), the one-hour idle drop, and the throwaway session of a Test with a typed secret (ADR 0062 Decision 5). Not when the session was dropped because the service answered an `expired` status, and not at shutdown or restart.
- **Where a logout goes**: only to the origin that issued that session (stored with it), checked again against the outbound rules. If that origin is now blocked, nothing is sent.
- **Bound work**: at most 4 logouts in flight per process; a logout that would be the fifth is skipped (the session expires on the service). Logouts run in their own goroutine with their own context, so a fetch never waits for one.
- **Manifest check**: `logout` only with `in: "session"`; `expired` may hold `401` and/or `403` as before. Plugins: `session` stays *built-ins only* (ADR 0062 Decision 7); no change to the plugin loader beyond the members it already refuses.

## Consequences
- Pi-hole v6 can be a built-in integration with the password (or an app password) as an optional secret.
- One more request per dropped session, best effort. A crash, restart or skipped logout leaves at most one session per connection until Pi-hole's own timeout: a known gap.
- Tests (in `internal/integration`, `httptest` only): a JSON login body holds exactly the configured members; `from: json` with missing, `null`, numeric and over-long values is a refusal; the header is sent only to the bound origin and replaces an integration-set header; a logout is sent once on secret replacement, address edit (to the old origin only), removal, idle drop and typed-secret Test, never after an `expired` answer, never followed when answered `302`, and the fifth concurrent logout is skipped; the logout answer never reaches the integration; the manifest check refuses `names` with `json`, `pointer` with `cookie`, reserved header names and a bad logout path.
