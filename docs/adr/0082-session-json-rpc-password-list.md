# 0082 — Session sign-in: a password-only JSON-RPC login (Deluge)

Status: accepted (design for [M19b](../specs/m19b-nzbget-deluge.md), Deluge). Extends [ADR 0062](0062-basic-and-session-sign-in.md), [ADR 0069](0069-session-json-header-logout.md) and [ADR 0081](0081-session-constants-extra-expired-body.md). Nothing in them is reopened: sessions in memory only, the credential gate and per-origin budget, origin binding, Test rules and "built-ins only" apply unchanged. Security answer relied on: issue #180, answer A (the host may sign in to Deluge's Web UI this way, as small opt-in session options used only by Deluge).

## Context
Deluge's Web UI signs in with `POST /json` and `{"method":"auth.login","params":[password],"id":1}`; the answer is the cookie `_session_id`. A wrong password is `200` with `"result": false`; an expired session is `200` with `"error":{"code":1,…}` ("Not authenticated"), never `401`/`403`. It has no user name.

ADR 0081 already gives what is needed for two of the three things the issue lists: `login.success` (`/result` equals `true`) closes the gate on a wrong password, and `expiredBody` (`/error/code`, codes `[1]`) renews the session. Constants (`method`, `id`) are strings, and Deluge echoes the `id` without caring about its type.

The only missing piece is the shape of the body: the password goes in a **list** (`params: [password]`), not in an object.

## Decision
`session.login` gains one optional member:

```json
"login": {
  "path": "/json", "body": "json", "nest": "params", "array": true, "password": "password",
  "constants": {"method": "auth.login", "id": "1"},
  "success": {"pointer": "/result", "equals": "true"}
}
```

- **`login.array`** (json only, needs `nest`, no `user`): the nest member is a one-element array holding only the password: `{"id":"1","method":"auth.login","params":["<password>"]}`. The `password` name is still required (the manifest check is unchanged) but names nothing in the body; the manifest check refuses `array` with a `user`, without `nest`, or on a form body.
- No other change: `success`, `expiredBody` (`{"pointer":"/error/code","codes":[1]}`, `expired` may then be empty), `value` (cookie `_session_id`), `send` (cookie) and `logout` come from ADR 0081 as they are. There is no logout: Deluge sessions expire on their own (an hour by default); NaviDock sends none.
- Data calls are `POST /json` JSON-RPC; the integration reads `result` and maps an `error` member (anything but code 1, which the host handled) to `invalid_response`, never passing its text on.

Plugins: unchanged, `session` stays built-ins only.

## Consequences
- Deluge can be a built-in with the Web UI password as the session secret.
- Tests (`internal/integration`, `httptest` only): the manifest check refuses `array` on a form body, without `nest` and with a `user`; the login body is exactly `{"id":"1","method":"auth.login","params":["<password>"]}`; a `200` with `result: false` closes the gate with no later login; a `200` with `error.code` 1 signs in once and repeats once.
- Risk: Deluge's Web UI has no brute-force lockout, but the credential gate and budget still apply, so a wrong password is sent once.
