# M3b1 — Auth: login, sessions & first admin (server)

Architecture: [ADR 0012](../adr/0012-auth-architecture.md). Security decisions: [ADR 0013](../adr/0013-m3-security-decisions.md) (answered on #28: 1C 2A 3A 4A). M3b was split: this part is the server; the `/login` page, user menu and "Users & login" dialog are M3b2.

## Goal
The server can turn login on with a first admin, sign users in and out with a session cookie, protect the API according to the "guests can view" setting, let a user change their own password, and an operator can turn login off from the host with `navidock -reset-auth`.

## Scope
- In: `internal/auth` (Argon2id hashing, `auth.json`, `sessions.json`, throttling, gate), `/api/auth/login`, `/api/auth/logout`, `/api/auth/settings`, `/api/auth/users/{name}/password`, session endpoint with the user, `-reset-auth` flag, `NAVIDOCK_SECURE_COOKIES`, `Cache-Control: private` on custom CSS.
- Out: UI (M3b2); adding/removing users and resetting another user's password (M3c); trusted proxy headers (M3d); OIDC (M3e).

## Acceptance criteria
- [x] AC1 (Go, `auth`): passwords are hashed with Argon2id (m=7168 KiB, t=5, p=1, 16-byte random salt, 32-byte key) into a PHC string `$argon2id$v=19$m=7168,t=5,p=1$<salt>$<key>` (raw base64). Verify accepts the right password, rejects a wrong one and a malformed string (no panic). At most one hash runs at a time.
- [x] AC2 (Go, `auth`): with no `auth.json` login is off and there are no users. Enabling with a first admin validates the username (1–32 of `[a-z0-9._-]`, stored lowercase) and password (8–256 characters), writes `auth.json` (`0600`, atomic) and survives a reload. A corrupt `auth.json` is a startup error, never "login off".
- [x] AC3 (Go, `auth`): sessions are random 256-bit tokens (base64url in the cookie); `sessions.json` (`0600`) stores only their SHA-256. A session ends after 7 days without use or 30 days after creation (fake clock), when revoked, or when its user no longer exists. Sessions survive a reload.
- [x] AC4 (Go, `auth`): throttling: after 5 failed logins in 15 minutes from one IP that IP gets "blocked for N seconds" until 15 minutes after the 5th failure; failures for one username from many IPs only add a growing delay (capped at 4 s) and never block. Old entries are pruned and the tables are capped in size.
- [x] AC5 (Go, HTTP): `POST /api/auth/login` (JSON) → `204` + cookie `navidock_session` (`HttpOnly`, `SameSite=Lax`, `Path=/`, `Max-Age` 30 days, `Secure` when the request came over TLS or `NAVIDOCK_SECURE_COOKIES=true`); unknown user and wrong password both → `401 invalid_credentials` (an unknown user still runs one hash); blocked IP → `429 too_many_attempts` + `Retry-After`; login while login is off → `409 login_disabled`. `POST /api/auth/logout` → `204`, session removed, cookie cleared (public, idempotent).
- [x] AC6 (Go, HTTP): `GET /api/auth/session` → `{"enabled","guestView","user":{"name"}|null}`, `no-store`.
- [x] AC7 (Go, HTTP): with login on, a protected *read* needs a session unless `guestView` is on; a *write* always needs a session. Denied requests get `401 unauthenticated` with `WWW-Authenticate: Session`. Turning login on at runtime makes the next request `401` (no restart).
- [x] AC8 (Go, HTTP): `GET`/`PUT /api/auth/settings` have the fixed class *write*. `PUT {"enabled","guestView","admin":{"username","password"}}`: switching login on needs `admin`; with no users it creates that user, otherwise it must match an existing user's password; either way the caller is signed in (cookie). While login is on, `enabled:false` turns it off (users kept) and `guestView` can be changed. Bad input → `422` with field details.
- [x] AC9 (Go, HTTP): `PUT /api/auth/users/{name}/password {"current","new"}` (fixed *write*) changes the signed-in user's own password after checking `current` (`401 invalid_credentials` if wrong, `403 forbidden` for another user's name until M3c) and ends that user's other sessions.
- [x] AC10 (Go, `cmd`): `navidock -reset-auth -data <dir>` turns login off, keeps the users, removes all sessions, prints one line and exits `0` without starting the server; with no `auth.json` it says so and exits `0`.
- [x] AC11 (Go): the route table test lists the new routes and classes; `/api/custom.css` sends `Cache-Control: private, no-cache`.

## Design notes
- `internal/auth`: `hash.go` (PHC encode/verify, one hash at a time, waiting at most 5 s for the slot — then `503 busy` — and a constant dummy hash for unknown users), `store.go` (`Service`: `Load(dir, opts)`, users + settings in `auth.json` `{"version":1,"enabled","guestView","users":[{"name","hash"}]}`, sessions in `sessions.json` `{"version":1,"sessions":[{"id":<sha256 hex>,"user","created","lastUsed"}]}`), `throttle.go`. The gate is `authGate` in `internal/server/auth.go`. All state lives in memory behind one mutex; a change is written to disk (`internal/atomicfile`) before it replaces the in-memory state, so a failed write changes nothing. `lastUsed` is written to disk at most once an hour per session, so reads do not write on every request.
- The server adapts `auth.Service` to its `Gate` interface (`authGate`); auth-management routes register with a fixed *write* class (`routeTable.writeOnly`).
- Error codes: settings input → `422 invalid_settings` (details `admin`, `admin.username`, `admin.password`); new password → `422 invalid_password` (detail `new`); a corrupt `sessions.json` is logged and ignored (everyone signs in again).
- `server.Options` gains `Auth *auth.Service`; when set, the gate defaults to it and the auth routes are registered. `main` always sets it, so in production the gate is never nil (ADR 0012).
- Logout is public: it only ends the caller's own session, so it needs no gate.
- Throttling counts an attempt as a failure as soon as it starts (forgiven on success) and allows one attempt in progress per IP, so parallel requests cannot get past the 5-failure block (review of #31). Names that are not valid usernames are counted only against the IP. A full table never evicts a still-blocked IP.
- Turning login off ends every session, so an old browser is not signed in again when login is turned back on.
- Client IP for throttling is the TCP peer (`RemoteAddr`); trusted proxies come in M3d.
- New dependency: `golang.org/x/crypto` (Argon2id; maintained by the Go team; decided in ADR 0013 Q3).

## Security considerations
- Every choice here is the maintainer's answer on #28 (ADR 0013); nothing new is decided.
- Enabling login needs a password even when users already exist (after `-reset-auth`), so nobody can switch login back on and lock the owner out without knowing a password.
- Request bodies are capped (4 KiB), JSON only, unknown fields rejected; cross-origin protection still runs before every handler.
- Constant-time compare for hashes; the same `401` and similar timing for unknown users.

## Test strategy
- Table-driven unit tests in `internal/auth` with a fake clock and `t.TempDir()`. Argon2 is slow (~tens of ms), so tests reuse a few hashes.
- HTTP tests through `server.New` with `httptest`; `cmd` test runs `run()` with `-reset-auth`.

## Risks / open questions
- `-reset-auth` must run with the server stopped: a running server keeps its state in memory and would overwrite the reset on its next write. Documented in the README and the flag help; not enforced.
- Behind a reverse proxy every client has the proxy's IP until M3d (trusted proxies), so 5 failures from anyone block logins through the proxy for 15 minutes.
- IPv6 clients: the maintainer chose C in [#32](https://github.com/juanfranem/navidock/issues/32): global IPv6 addresses are counted per /64 (one attacker usually owns a whole /64), while private and local IPv6 (ULA `fc00::/7`, link-local `fe80::/10`) and IPv4 are counted per address, so LAN devices reaching NaviDock over IPv4, ULA or link-local addresses keep separate budgets (devices using global IPv6 addresses of one /64 share it). IPv6 that embeds an IPv4 client (NAT64 `64:ff9b::/96`, `64:ff9b:1::/48`, 6to4 `2002::/16`) counts as that IPv4 address. An attacker holding a larger prefix (e.g. a /48) still gets one budget per /64; the single hash slot (AC1) remains the real limit there.
- Argon2id with 7 MiB per hash and one hash at a time keeps RAM inside the 50 MB budget; idle RAM is measured in the PR.
