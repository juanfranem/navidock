# 0083 — Session sign-in: the session may be sent as `Authorization` (opt-in, built-ins only)

Status: accepted (design for [M19e1](../specs/m19e1-beszel-gatus-healthchecks.md), Beszel). Extends [ADR 0069](0069-session-json-header-logout.md), which refused `Authorization` as the session header name. Security answer relied on: issue #183, answer A. Nothing else in ADR 0062/0069/0081 is reopened.

## Context
Beszel is built on PocketBase: `POST /api/collections/users/auth-with-password` (JSON `identity` + `password`) answers `{"token": …}` and every later request must carry that token in `Authorization` (the raw token, no `Bearer`). The tokens expire (about 14 days), so a pasted long-lived token (option B) would break by itself.

## Decision
- `session` gains `allowAuthorization` (bool, default false). `send.name` may be `Authorization` only when it is true; the manifest check still refuses it otherwise. The other denied names (Cookie, Host and the like) stay refused.
- Only built-in manifests can carry a session secret at all (plugins are refused, unchanged), so the opt-in cannot be reached from user-defined connections.
- The host sends the value exactly as read from the login answer, with no prefix, replacing any `Authorization` the integration set. All ADR 0062 rules apply: e-mail and password are secrets stored by the host, the token lives in memory only, is sent only to the connection's own origin (never after a redirect to another origin), is never echoed in a value, error or log, a refused password is not retried, and one re-login happens on `401`/`403`.
- PocketBase answers `400` to a wrong password (not `401`). `login.refused: [400]` (the only value accepted) makes that answer a refusal like a `401`, so the credential gate keeps the rule "a refused password is not retried". Without the member `400` stays "any other status", as before.
- A package that has the opt-in still never sees the password or the token.
