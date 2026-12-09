# 0077 — TrueNAS over JSON-RPC 2.0 on a WebSocket, one short connection per fetch

Status: proposed (design for the TrueNAS part of [M19d1](../specs/m19d1-truenas-nut.md)). The transport and client shape below are architecture and decided here; **how the API key is sent is not**: it is open security question Q1 of that spec, and nothing in this ADR is built before it is answered.

## Context
- TrueNAS deprecated its REST API (`/api/v2.0`, `Authorization: Bearer <key>`) in 25.04 and removes it in TrueNAS 26 ([26 version notes](https://www.truenas.com/docs/scale/26/gettingstarted/versionnotes/); the [API reference](https://www.truenas.com/docs/scale/api/) still says 27; users report 26 already dropped it). 25.10 raises a daily alert for every REST login. A new integration built on REST would break within months.
- The supported API is JSON-RPC 2.0 over a WebSocket at `/api/current` (versioned paths `/api/v25.10.x` also exist): requests `{"jsonrpc":"2.0","id":…,"method":…,"params":[…]}`, answers with `result` or `error` (`code`, `message`, `data.errname`); no batches ([jsonrpc](https://api.truenas.com/v25.10/jsonrpc.html)).
- A socket must sign in before it may call methods. Non-interactive clients use `auth.login_ex` with `{"mechanism":"API_KEY_PLAIN","username":…,"api_key":…}`; the answer's `response_type` is `SUCCESS`, `AUTH_ERR`, `EXPIRED`, `OTP_REQUIRED` or `REDIRECT` ([auth.login_ex](https://api.truenas.com/v25.10/api_methods_auth.login_ex.html)). TrueNAS 26 adds SCRAM-SHA-512 for API keys. **TrueNAS revokes a user-linked API key that is sent over plain HTTP** ([API reference](https://www.truenas.com/docs/scale/api/)).
- Read methods needed: `pool.query`, `disk.query`, `disk.temperatures`, `alert.list`, `system.info` (Test). A user with the `READONLY_ADMIN` role can call them.
- The host has no WebSocket code; the standard library has no WebSocket client. `net/http` returns a writable `resp.Body` for a `101 Switching Protocols` answer, so a WebSocket can be opened through the host's outbound client and keep its rules (ADR 0018: no link-local or metadata address, redirect limits; ADR 0023: TLS choice bound to the connection).

## Decision 1 — WebSocket client: `github.com/coder/websocket`
Options:
1. **`github.com/coder/websocket`** (ISC, zero dependencies, context-first). `DialOptions.HTTPClient` takes our outbound client (handshake through `env.HTTP`-equivalent transport, same address and TLS rules); `SetReadLimit` caps a message; it also has `Accept`, so tests run a fake TrueNAS on `httptest` with the same library. *Chosen.* PR justification line: "RFC 6455 client and test server; the standard library has none; framing is security-sensitive code we should not hand-write."
2. **Hand-written RFC 6455 client** in `internal/`. No dependency, but ~300 lines of framing, masking, fragmentation and close handling, plus a test server of our own: more code to get wrong than the dependency it saves.
3. **`golang.org/x/net/websocket`**. Its own docs point to other packages; no read limit per message; no context support.

Rules for its use: no compression (`CompressionDisabled`), read limit 4 MiB per message, the handshake's redirects are not followed (a `3xx` is `invalid_response`), the dial uses the fetch's context and deadline. Only the host package that opens the socket imports the library; integrations see an interface.

## Decision 2 — One short-lived socket per fetch
Options: (a) per fetch: dial, sign in, call 1–2 methods, close; (b) one long-lived socket per connection kept by the host, like ADR 0062 sessions; (c) subscriptions (`core.subscribe`) pushing updates.
*Chosen: (a).* Cards refresh every 1–5 minutes, so a socket per fetch costs one TLS handshake and one login per card per minute at most; nothing stays open between fetches (RAM budget, no reconnect logic, no goroutine per connection). (b) and (c) can come later without changing the integration's code because the integration only gets a "call" function. Known cost: TrueNAS writes each API login to its audit log; the docs page tells users which cards and TTLs cause how many logins.

## Decision 3 — The integration never holds the socket's credential
The integration receives `Call(ctx, method string, params any, out any) error` on an already signed-in socket, opened by the host for the card's bound connection (origin, `insecureTls`, secret revision). How the host signs the socket in (which mechanism, which scheme is allowed) is Q1. Whatever the answer, these hold:
- The socket is opened only to the connection's origin, at the constant path `/api/current` appended to the typed URL (sub-path kept).
- The credential is never in a URL, a log line, an error text or a value; the echo check of ADR 0023 also covers it.
- A sign-in refusal (`AUTH_ERR`, `EXPIRED`) closes the credential gate of ADR 0062 Decision 3 for that key and counts against the per-origin budget of Decision 5, as a session login does. `OTP_REQUIRED` and `REDIRECT` are refusals with their own error text ("this account needs a one-time code; use an API key of an account without 2FA" / "unsupported").
- Plugins cannot use it (built-ins only, as ADR 0062 Decision 7).

## Decision 4 — Errors
JSON-RPC `error` with `data.errname` `ENOMETHOD` → `invalid_response`; `EACCES` or `ENOTAUTHENTICATED` → `missing_permission` (ADR 0066) naming the `READONLY_ADMIN` role; any other error → `upstream_status`; a message over the cap, a non-JSON frame or an `id` mismatch → `invalid_response`; dial failures map like HTTP transport errors (`upstream_unreachable`, `upstream_timeout`, `blocked_address`). A handshake answered with an HTTP status maps through `integration.StatusError`.

## Consequences
- One new dependency (Decision 1), used only by the host's WebSocket helper.
- The outbound transport chain must return the raw `101` body: no wrapper in the chain may replace `resp.Body` for an upgrade answer; a test dials through the real outbound client.
- TrueNAS versions without `/api/current` (SCALE 24.10 and older, CORE) are not supported; the Test answers `invalid_response` and the docs say "TrueNAS 25.04 or later".
- If Q1 is answered "SCRAM", the host's sign-in step changes; the integration code does not.
