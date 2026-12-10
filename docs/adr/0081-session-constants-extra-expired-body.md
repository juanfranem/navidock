# 0081 — Session sign-in: constant login members, a success match, an extra header and body "expired" codes

Status: accepted (design for [M19d2](../specs/m19d2-synology-openmediavault.md)). Extends [ADR 0062](0062-basic-and-session-sign-in.md) and [ADR 0069](0069-session-json-header-logout.md) the way ADR 0069 extended 0062 for Pi-hole. Nothing in those two is reopened: sessions in memory only, the credential gate and per-origin budget, origin binding, Test rules and "built-ins only" apply unchanged. Security answers relied on: issue #187, Q3 = A (extend the host's declared session sign-in to the new services) and Q4 = A (accounts with 2FA are not supported; the refusal says so).

## Context
- **Synology DSM 7** signs in with `POST /webapi/entry.cgi`, a form made of constant parameters (`api`, `version`, `method`, `format=cookie`, `enable_syno_token=yes`) plus `account` and `passwd`. It answers **`200` also to a wrong password**: `{"success":false,"error":{"code":400}}`. On success the session is cookie `id` and the answer carries `data.synotoken`, which every later request must send as header `X-SYNO-TOKEN`. An expired session is again `200` with `error.code` 106, 107 or 119. Logout is a `POST` to the same path with a constant form.
- **OpenMediaVault 6/7** signs in with `POST /rpc.php` and a JSON body `{"service":"session","method":"login","params":{"username":…,"password":…}}`. `200` with `response.authenticated: false` is a wrong password; the session is a cookie. Logout is a `POST` with `{"service":"session","method":"logout","params":null}`. An expired session is `401`.

ADR 0062/0069 cannot say any of this: login bodies hold only the user and password, "accepted" is the status plus a session value, "expired" is a status, one value goes back, logout is a `DELETE`.

## Decision
The `session` object gains these optional members. All are data in the manifest, checked at start-up; none lets an integration see the password, the session or the token.

```json
"session": {
  "login": {
    "path": "/webapi/entry.cgi", "body": "form", "user": "account", "password": "passwd",
    "constants": {"api": "SYNO.API.Auth", "version": "6", "method": "login", "format": "cookie", "enable_syno_token": "yes"},
    "success": {"pointer": "/success", "equals": "true"}
  },
  "value":   {"from": "cookie", "names": ["id"]},
  "send":    {"in": "cookie"},
  "extra":   {"pointer": "/data/synotoken", "header": "X-SYNO-TOKEN"},
  "expired": [401],
  "expiredBody": {"pointer": "/error/code", "codes": [106, 107, 119]},
  "logout":  {"path": "/webapi/entry.cgi", "method": "POST", "body": "api=SYNO.API.Auth&version=6&method=logout"}
}
```

- **`login.constants`**: up to 8 members, names as the user and password names, values printable ASCII ≤ 128. Form: more parameters. JSON: more top-level members. The manifest check refuses a constant whose name is the user, the password or the `nest` member. The user and password are set last, so nothing can override them.
- **`login.nest`** (json only): the user and password go inside an object of this name (`params`) instead of at the top. Nothing else is ever inside it.
- **`login.success`**: a JSON pointer in the login answer (the ADR 0069 pointer rules) and the text a string, boolean or number there must equal. With `200`/`204` and a session value, a login is a sign-in **only if** this holds; otherwise it is a refusal and the gate closes (as qBittorrent's `200` without a cookie). The answer is read up to 64 KiB. Success needs the status **and** the pointer.
- **`extra`**: one more string of the login answer (same pointer and value rules as a session value), sent as a header on every request to the bound origin and on the logout, replacing any header of that name the integration set. Header names follow the `send` header rules; `Cookie`, `Authorization`, `Host`, `Content-Length` and the other reserved names are refused, and so is the session header's own name. A missing or malformed value means no header, never a refusal (the service decides). It is taken from the login answer only, never from a data answer.
- **`expiredBody`**: for answers with status `200` to a request that carried the session, the number at `pointer` (1–8 codes of 1–9999) in the JSON body means "expired", like an `expired` status: one re-login and one repeat of the request, subject to the existing "signing in again too soon" rule and budget. The host reads up to 64 KiB of the body to look (the body is decoded in memory); the body is put back whole, so the integration reads the same answer, and a larger body is passed on unchecked. A code that stays after the one retry goes to the integration, which maps it (DSM: `upstream_unauthorized`). `expired` may be empty when `expiredBody` is set.
- **`logout.method` and `logout.body`**: `method` is empty (the `DELETE` of ADR 0069) or `POST` with a constant `body` of at most 512 printable ASCII bytes, sent with the login's body type (`application/x-www-form-urlencoded`, or `application/json` and then valid JSON). The same rules as ADR 0069 hold: only to the issuing origin, no redirects, 5 s, at most 4 in flight, never after an "expired" answer, never seen by the integration; the extra header goes with it.

- **Login storm guard** (applies to `expired` statuses and `expiredBody` alike): the host counts, per session key, the fresh sessions in a row that the service called expired on their first request (a login that gives a session the service rejects at once, or a missing extra token). A fresh session that works resets the count. After 2 in a row the host treats it as a refusal: the gate closes as for a failed login (only a Test opens it again), a budget slot is taken so ADR 0062's limit applies, and the dropped session is logged out. Without it, a service that expires every new session would see a login every minute.

Plugins: unchanged, `session` stays built-ins only.

## What is not decided here
DSM refusal codes are all one refusal to the host (`upstream_unauthorized`); the integration cannot tell 2FA from a wrong password because it never sees the login answer. The help text and the docs name 2FA and DSM's auto-block (see the integration pages).

## Consequences
- Synology DSM 7 and OpenMediaVault 6/7 can be built-in integrations with a dedicated account's password as the session secret.
- A "200" body is now looked at (up to 64 KiB) for connections that declare `expiredBody`, only; others are untouched.
- Tests (`internal/integration`, `httptest` only): the manifest check refuses constants that collide, bad names and values, a nest on a form body, bad pointers, reserved or duplicate extra headers, empty or duplicate codes, a bad logout method or body; a form login with constants and a nested JSON login hold exactly their members; a `200` with a refusal in the body closes the gate and no later fetch logs in; `106`/`107`/`119` signs in once and repeats once; another code and a body over 64 KiB reach the integration whole; a token in a data answer is ignored; the cookie and token reach only the bound origin and never a URL; the POST logout is sent once on drop with cookie, token and constant body, and never after "expired".
