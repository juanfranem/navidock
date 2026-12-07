# M3d — Auth: reverse-proxy header auth

Decision: [ADR 0013](../adr/0013-m3-security-decisions.md) Q5 = B (#28). Architecture: [ADR 0012](../adr/0012-auth-architecture.md). Builds on M3b1/M3b2.

## Goal
People who already sign in at their reverse proxy (Authelia, Authentik, oauth2-proxy…) are signed in to NaviDock by the user header the proxy sends, without a NaviDock password. Behind a trusted proxy, throttling and the `Secure` cookie flag use the real client address and scheme.

## Scope
- In: `NAVIDOCK_AUTH_HEADER` / `-auth-header` and `NAVIDOCK_TRUSTED_PROXIES` / `-trusted-proxies` (env/flag only); header user in the gate and session endpoint; `X-Forwarded-For` / `X-Forwarded-Proto` from trusted peers; UI hides "Sign out" and "Change password" for proxy users; README.
- Out: editing these settings from the panel (ADR 0013 Q5 says host only); OIDC (M3e).

## Acceptance criteria
- [x] AC1 (Go): `-trusted-proxies` takes a comma-separated list of IPs and CIDRs (IPv4 and IPv6); a bad entry is a startup error naming it. `-auth-header` without `-trusted-proxies` is a startup error (the header would be trusted from nobody, or worse, everybody). `-trusted-proxies` alone is allowed (forwarded address/scheme only).
- [x] AC2 (Go): the header is honoured only when the TCP peer is a trusted proxy. From any other peer it is ignored (a request that sends it directly gets `401` when login is on). An empty or invalid value (over 128 bytes, or control characters) is ignored.
- [x] AC3 (Go): with the header honoured, protected reads and writes are allowed when login is on, and `GET /api/auth/session` reports `{"user":{"name":<header value>,"source":"proxy"}}`; cookie users report `"source":"session"`. The header user needs no local account and gets no session cookie.
- [x] AC4 (Go): from a trusted peer, the client IP for throttling is the right-most `X-Forwarded-For` address that is not itself a trusted proxy (the peer if there is none or it does not parse); from other peers `X-Forwarded-For` is ignored. `X-Forwarded-Proto: https` from a trusted peer sets the `Secure` cookie flag.
- [x] AC5 (Go): a proxy user cannot use `PUT /api/auth/users/{name}/password` (no local session → `401`), and `POST /api/auth/logout` stays harmless for them.
- [x] AC6 (Vitest/Playwright): `getSession` parses `source`; for proxy users the user menu shows the name without "Sign out" and "Change password".
- [x] AC7: README documents both settings with an Authelia-style example and the warning that the port must not be reachable except through the proxy.

## Design notes
- `internal/server/proxy.go`: `type TrustedProxies []netip.Prefix` (`contains(addr)`), `ParseTrustedProxies(string) (trustedProxies, error)`; `clientIP(r)` and `isHTTPS(r)` use them. Options gain `AuthHeader string` and `TrustedProxies`.
- The header user is read per request (`proxyUser(r)`), never stored. `authGate.Allow` and `sessionHandler` check it before the cookie.
- Header values are shown as-is (trimmed); they are not usernames of local accounts, so the local username rules do not apply.

## Security considerations
- All choices come from ADR 0013 Q5 = B. The header is trusted only from listed peers; the README must say the NaviDock port must be reachable only through the proxy.
- `X-Forwarded-For` parsing walks from the right so a client cannot spoof its address by prepending entries.

## Risks / open questions
- The e2e server trusts 127.0.0.1 with header `X-Test-User`, so one Playwright test can act as the proxy; other tests never send it.
- IPv6 grouping for throttling is still open in #32.
- Every user the proxy names has full access, including the login settings: ADR 0013 Q5 = B says any user it names is signed in, and there are no roles before M3c. The README says so.
- Review hardening: a header sent more than once is ignored (an appending proxy would keep the visitor's value), `X-Forwarded-Proto` uses its right-most value, `0.0.0.0/0` and `::/0` are refused, IPv4-mapped CIDRs are unmapped.
