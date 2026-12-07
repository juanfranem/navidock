# 0013 — M3 security decisions

Status: **accepted** — answered by the maintainer on #28 (see Decisions). Each question below was a security/auth decision reserved to the maintainer (CLAUDE.md). The architecture they plug into is [ADR 0012](0012-auth-architecture.md).

## Context
Login is optional and off by default (ADR 0012). While it is off, anyone who can reach the port can already change everything (ADR 0007, S2). M3 must let the owner close that door without making homelab setups (plain http on a LAN, Docker, Unraid, a Raspberry Pi) painful.

References: OWASP [Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html), [Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html) and [Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html) cheat sheets; NIST [SP 800-63B](https://pages.nist.gov/800-63-4/sp800-63b.html) (length over composition rules); Go [`crypto/pbkdf2`](https://pkg.go.dev/crypto/pbkdf2) (stdlib since 1.24), [`golang.org/x/crypto/argon2`](https://pkg.go.dev/golang.org/x/crypto/argon2), [`golang.org/x/crypto/bcrypt`](https://pkg.go.dev/golang.org/x/crypto/bcrypt); Authelia [trusted header SSO](https://www.authelia.com/integration/trusted-header-sso/introduction/); Glance auth ([docs](https://github.com/glanceapp/glance/blob/main/docs/configuration.md)).

## Q1 — What does login protect when it is on?
- **A. Editing only.** Anyone can view the dashboard; saving, import, theme import and user management need a login. Simplest, but link URLs (internal hostnames) stay visible to anyone on the network.
- **B. Everything.** Viewing also needs a login. Private, but wall-mounted tablets and family members need an account.
- **C. B with a setting "Guests can view the dashboard"** (default **off**). Owner chooses; editing always needs a login.
- In all options every signed-in user can edit (no read-only role in M3).
- **Recommendation: C.**

## Q2 — How is login turned on, and how does a locked-out owner recover?
- **A. From the control panel by anyone who can edit today:** "Turn on login" asks for the first admin's name and password, creates it and signs them in. Recovery: a command run on the host (`navidock -reset-auth`, e.g. via `docker exec`) turns login off and keeps the users. It gives nobody new power: while login is off, that person can already change everything.
- **B. A + a one-time setup code** printed in the server log, required to turn login on. Stops someone else on the LAN from claiming the admin first, at the cost of reading container logs.
- **C. Only from the host** (env var `NAVIDOCK_AUTH=on` + `navidock -add-user`). No panel race, but breaks "everything configurable from the web panel".
- **Recommendation: A** (with the `-reset-auth` recovery).

## Q3 — How are passwords stored?
All options store a self-describing PHC string per user in `auth.json` (`0600`), with a random 16-byte salt; passwords are 8–256 characters, no composition rules (NIST 800-63B).
- **A. Argon2id** (`golang.org/x/crypto/argon2`, maintained by the Go team): OWASP's first choice, using its low-memory profile m=7 MiB, t=5, p=1; at most one hash at a time, so RAM stays far inside the budget. One dependency.
- **B. bcrypt cost 12** (`golang.org/x/crypto/bcrypt`): tiny memory, widely used; OWASP lists it as legacy; passwords over 72 bytes must be refused.
- **C. PBKDF2-HMAC-SHA256, 600 000 iterations** (standard library `crypto/pbkdf2`): zero dependencies, OWASP's FIPS option, but cheaper to crack on GPUs than A or B.
- **Recommendation: A.**

## Q4 — Sessions and login throttling
- **A. Random 256-bit token in a cookie, stored server-side only as its SHA-256 in `sessions.json` (`0600`).** Survives restarts, can be revoked (sign out, password change ends the user's other sessions). Expires after 7 days without use, 30 days at most.
- **B. A, kept in memory only.** Nothing on disk; every restart or update signs everyone out.
- **C. Stateless signed cookie** (HMAC key in the data dir). No session file, but a stolen cookie cannot be revoked short of rotating the key (which signs everyone out).
- Cookie in all options: `HttpOnly`, `SameSite=Lax`, `Path=/`; `Secure` when the request arrived over HTTPS (directly, or via a trusted proxy if Q5 = B) or when `NAVIDOCK_SECURE_COOKIES=true`. Plain-http LAN use keeps working.
- Throttling in all options (in memory): after 5 failed logins in 15 minutes from the same client IP, that IP gets `429` for 15 minutes. Failures for one username from many IPs only slow its logins down (a growing delay of a few seconds at most), never block them, so nobody can lock the owner out just by guessing their name. The client IP is the TCP peer unless Q5 = B makes a proxy trusted.
- **Recommendation: A**, with the cookie and throttling rules above.

## Q5 — Reverse-proxy header auth (Authelia, Authentik, oauth2-proxy…)
- **A. Not in M3.** Users who want SSO keep login off and protect NaviDock in their proxy, as today.
- **B. Opt-in, host-configured:** `NAVIDOCK_AUTH_HEADER=Remote-User` and `NAVIDOCK_TRUSTED_PROXIES=<IPs/CIDRs>` (both required, env/flag only, not editable from the panel). The header is honoured only when the TCP peer is a listed proxy; any user it names is signed in (no local account needed). From those peers `X-Forwarded-For`/`-Proto` are also used for throttling and the `Secure` cookie flag.
- **C. Header trusted from any peer.** No setup, but anyone who reaches the port directly can impersonate any user.
- **Recommendation: B.**

## Q6 — OIDC
- **A. Not in M3**; revisit after 1.0 if asked. Q5 = B already gives SSO through any OIDC-capable proxy.
- **B. In M3 with `github.com/coreos/go-oidc` + `golang.org/x/oauth2`** (two dependencies): login with Authentik/Keycloak/Google directly; client secret stored in the data dir.
- **C. In M3, hand-written on the standard library** (code flow + PKCE, JWKS signature checks): no dependency, but ~500 lines of security-critical code to maintain.
- **Recommendation: A.**

## Decisions
Maintainer's answer on [#28](https://github.com/juanfranem/navidock/issues/28): **1C 2A 3A 4A 5B 6B**.
- **Q1 = C:** login protects everything; a setting "Guests can view the dashboard" (default off). Auth management always needs a signed-in user (ADR 0012).
- **Q2 = A:** turned on from the panel by whoever can edit, creating the first admin; recovery with `navidock -reset-auth` on the host.
- **Q3 = A:** Argon2id (m=7 MiB, t=5, p=1, one hash at a time). New dependency `golang.org/x/crypto`, maintained by the Go team.
- **Q4 = A:** random token cookie, SHA-256 stored in `sessions.json`, 7 days idle / 30 days max. Throttling as written above (hard block per IP only; per-username failures only slow down). This per-IP refinement came from the security review of #29 after the answer; it only narrows the block and does not change the option chosen.
- **Q5 = B:** header auth opt-in via `NAVIDOCK_AUTH_HEADER` + `NAVIDOCK_TRUSTED_PROXIES`, env/flag only.
- **Q6 = B:** OIDC built in with `github.com/coreos/go-oidc` + `golang.org/x/oauth2` (milestone M3e). Its open details (where the client secret lives, whether OIDC users need a local account, the redirect URL) are decided when M3e is designed; anything security-relevant there goes back to the maintainer.
