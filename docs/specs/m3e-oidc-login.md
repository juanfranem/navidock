# M3e1 — Auth: OIDC login (server) 🔒

Architecture: [ADR 0020](../adr/0020-oidc-login.md) (proposed). Built on [ADR 0012](../adr/0012-auth-architecture.md) and [ADR 0013](../adr/0013-m3-security-decisions.md) Q6 = B (#28: `go-oidc` + `oauth2`). Builds on M3b1/M3b2, M3c (users) and M3d (trusted proxies). The UI is [M3e2](m3e2-oidc-login-ui.md).

**Status: answered.** The maintainer chose the recommended option for every question in [#42](https://github.com/juanfranem/navidock/issues/42) (`A C A A A A A A`), so all criteria hold as written.

## Goal
An operator points NaviDock at an OpenID Connect provider (Authentik, Keycloak, Authelia, Google…). A local user links their account to their provider identity once, and from then on signs in through the provider instead of typing a NaviDock password.

## Scope
- In: OIDC settings (env/flags), lazy discovery, authorization code flow with PKCE + state + nonce, ID token verification, `GET /api/auth/oidc/login`, `GET /api/auth/oidc/callback`, `POST`/`DELETE /api/auth/oidc/link`, `sso` and `user.linked` in `GET /api/auth/session`, `oidc` link on users in `auth.json`, mock provider `internal/auth/oidctest`, README section.
- Out: UI (M3e2); several providers; roles or group mapping; RP-initiated or back-channel logout; refresh tokens; editing OIDC settings from the panel (pending Q1).

## Acceptance criteria
- [x] AC1 (Go, `cmd`): `-oidc-issuer`, `-oidc-client-id`, `-oidc-client-secret-file` (or env `NAVIDOCK_OIDC_CLIENT_SECRET`), `-oidc-redirect-url`, `-oidc-name` with `NAVIDOCK_OIDC_*` env equivalents. None set = OIDC off. A partial set is a startup error naming the missing setting; an issuer or redirect URL that is not `https` (loopback hosts excepted), or a redirect URL whose path is not `/api/auth/oidc/callback`, is a startup error. The secret file is read once; its trailing newline is trimmed; the secret never appears in logs or errors.
- [x] AC2 (Go, `auth`): discovery runs on the first SSO request, not at startup; the provider is cached after success; after a failure the next attempt waits at least 30 s (fake clock) and the request gets `unavailable`. A discovery document whose `issuer` differs from the configured one (also by a trailing slash) is refused. Every IdP call uses the injected HTTP client with a 10 s deadline and a 1 MiB response cap.
- [x] AC3 (Go, HTTP): `GET /api/auth/oidc/login?next=/x` → `302` to the provider's `authorization_endpoint` with `response_type=code`, `client_id`, the configured `redirect_uri`, `scope=openid`, a random `state` and `nonce` (≥ 128 bits each), `code_challenge` and `code_challenge_method=S256`; sets cookie `navidock_oidc=<state>` (`HttpOnly`, `SameSite=Lax`, `Path=/api/auth/oidc/`, `Max-Age=600`). An unsafe `next` (`//evil`, `https://…`, `/\…`) becomes `/`. The pending table holds at most 100 flows (oldest evicted).
- [x] AC4 (Go, HTTP): the callback signs nobody in and answers `303 /login?sso_error=<code>` for: missing cookie, cookie ≠ `state`, unknown state, state used twice, flow older than 10 min → `expired`; `?error=access_denied` → `denied`; token endpoint error, missing `id_token`, bad signature, `alg` not advertised (incl. `none`), wrong `iss`, `aud` without the client id, several audiences with wrong `azp`, expired token, wrong or missing `nonce` → `failed`; discovery down → `unavailable`. The token request carries the PKCE `code_verifier` matching the challenge (checked by the mock). The flow cookie is cleared in every case.
- [x] AC5 (Go, HTTP): with login on, a callback whose verified `iss`+`sub` is linked to a local user creates a normal session for that user (same `navidock_session` cookie and lifetime as password login) and redirects `303` to the `next` stored at start. An unlinked identity → `not_linked`, no session. With login off → `login_disabled`. Password login keeps working with OIDC configured.
- [x] AC6 (Go, HTTP): `POST /api/auth/oidc/link` (fixed *write*, JSON `{}`) needs a local session (a proxy-header user or no session → `401`) and returns `200 {"url"}` + flow cookie; the callback of that flow stores `{"iss","sub"}` on the user who started it and redirects `303 /?sso=linked`. If that identity is already linked to another user → `/?sso_error=already_linked`, nothing changes; if the starting session ended meanwhile → `expired`. Linking again replaces the user's previous link. `DELETE /api/auth/oidc/link` → `204` and removes it.
- [x] AC7 (Go, `auth`): links are written to `auth.json` atomically before taking effect (failed write changes nothing) and survive a reload; a file with no links is unchanged from today; deleting a user (M3c) removes their link; a link whose `iss` differs from the configured issuer never matches.
- [x] AC8 (Go, HTTP): with OIDC not configured, every `/api/auth/oidc/*` route → `404 sso_not_configured` and `GET /api/auth/session` has `"sso":null`; configured, it has `"sso":{"name":<-oidc-name>}` and session users have `"linked":bool`. The route-table test lists `/api/auth/oidc/login` and `/api/auth/oidc/callback` as public and `/api/auth/oidc/link` as fixed write.
- [x] AC9: README section "Single sign-on (OIDC)" with the settings, the redirect URL to register at the provider, Authentik and Keycloak examples, how to link an account, and recovery (password login and `-reset-auth` still work). `go test -race ./...`, lint and `govulncheck` pass; `security-reviewer` passes; binary size and idle RAM reported. — *Done: README section, `go test ./...` (plain, Windows without cgo; `-race` runs in CI), golangci-lint, govulncheck (no vulnerabilities); binary 9.2 MiB (`-s -w`, windows/amd64), idle working set ≈ 12 MB with OIDC configured. `security-reviewer` passed on PR #50 after the review fixes.*

- [x] AC10 (#51 = A, follow-up): `POST /api/auth/oidc/link` takes `{"password"}`, the caller's current password, checked with the login throttle before any flow starts (wrong or missing → `401 invalid_credentials`, too many → `429`), so a borrowed session alone cannot link another identity. The user menu asks for it in a small dialog.

## Design notes
- See ADR 0020 for the flow, endpoints, error codes and code layout. `auth.OIDC` takes an `*http.Client`: production passes `outbound.NewClient(Options{Timeout: 10s, MaxRedirects: 0})` wrapped with the 1 MiB body cap; tests pass the `httptest.NewTLSServer` client.
- The callback order of checks is fixed in ADR 0020 so that every failure path is tested in AC4 before mapping is reached.
- `next` is validated with the same rules as the UI's `safeReturnPath` (M3b2 AC2); the Go copy shares its test cases as a table.
- `user.linked` is reported only for session users; proxy users (M3d) have no local account to link.
- New dependencies: `github.com/coreos/go-oidc/v3` (OIDC discovery and ID token verification, decided in ADR 0013 Q6) and `golang.org/x/oauth2` (code exchange and PKCE helpers, same decision). `go-jose/v4` comes in through go-oidc.

- Choices made while building (closest to ADR 0020):
  - `GET /api/auth/oidc/login` with login off answers `303 /login?sso_error=login_disabled`, and with the provider down `303 /login?sso_error=unavailable`, instead of sending the browser to the provider first.
  - `POST /api/auth/oidc/link` with the provider down answers `503 {"error":"sso_unavailable"}`.
  - A link flow remembers the session token that started it; at the callback that session must still be valid and belong to the same user, otherwise `/?sso_error=expired`. Failures of a link flow go to `/?sso_error=<code>`, of a sign-in flow (or when the flow is unknown) to `/login?sso_error=<code>`.
  - Linking the identity a user already has is a no-op success; `DELETE` with no link is `204`.
  - `user.linked` is `true` only for a link to the configured issuer, so a link left from another issuer shows as not linked.
  - `-oidc-name` alone (without the four required settings) leaves single sign-on off. There is no flag for the raw secret (it would show in the process list); only `NAVIDOCK_OIDC_CLIENT_SECRET` or the secret file. A redirect URL with a query is refused.
  - The Go `safeReturnPath` shares the UI's cases; Go's URL resolver turns `/x/..//evil.example` into the same-site `/evil.example` where the browser refuses it as `//evil.example`: both stay on this site.

- PR review fixes (#50):
  - `GET /api/auth/users` reports `"linked"` per user (a link to any issuer, so one left from an earlier provider can be seen and removed), and `DELETE /api/auth/users/{name}/oidc` (fixed write, any signed-in user including proxy users, audited as "single sign-on unlinked") removes it: `204` also when there was none, `404 unknown_user`.
  - Unlinking ends the user's sessions before the change is written (restored if the write fails, as for `SetPassword`); the caller's own current session stays when they unlink themselves. A password reset by another user (`SetPassword`) also removes the link; changing your own password does not.
  - `/api/auth/oidc/login` and `POST /link` share a per-address token bucket (the password throttle's address key: IPv4 or IPv6 /64): 10 starts at once, then one per 6 s. Over it: `303 /login?sso_error=too_many_attempts`, or `429 too_many_attempts` with `Retry-After: 6` for `/link`. At most 1000 addresses are tracked; past that, addresses with a full bucket are forgotten, and new ones are refused while none can be. Each address holds at most 10 pending flows (its oldest goes first) before the global cap of 100 evicts anyone's.
  - The provider's `error` value is logged cut to 64 bytes. The flow cookie is `Secure` also when the redirect URL is https. A capped provider answer whose probe read returns nothing and no error fails instead of reading on.
  - Discovery runs without the request's cancellation (only the 10 s deadline), so a visitor who leaves cannot record a failure that pauses SSO for 30 s. The 10 s limit is a package variable so a test with a stalling mock can check it.
  - `login_disabled` (at start or callback) goes to `/?sso_error=login_disabled`: the sign-in page would redirect away while login is off.
  - No password re-check before linking (asked of the maintainer separately).

## Security considerations
- Every security choice is listed below as Q1–Q8, with the maintainer's answers recorded in ADR 0020.
- Link CSRF: linking is started only by a cross-origin-protected `POST` from a local session, and the callback links to the user stored in the pending flow, never to whoever is signed in at callback time.
- Login CSRF / code injection: the callback needs the flow cookie equal to `state`, a single-use pending entry, PKCE and a matching nonce.
- Open redirect: `next` is stored server-side at start and validated as a same-site path; the callback never reads a return URL from its own query.
- Logs carry the error code, client IP and IdP error string, never codes, tokens or the client secret.

## Test strategy
- `internal/auth/oidctest`: a mock provider on `httptest.NewTLSServer` serving `/.well-known/openid-configuration`, `/jwks`, `/token` (and `/authorize`, which just redirects back with a code). It generates an RSA and an ECDSA key per test, signs ID tokens with a 30-line stdlib JWS helper, and exposes knobs: claims override (iss, aud, azp, exp, nonce, sub), `alg`, a wrong signing key, token endpoint error, discovery down, issuer mismatch, and it records the received `code_verifier` to check it against the challenge.
- Fixtures in `internal/auth/oidctest/testdata/` (embedded by the mock, so tests of every package can use it): `discovery.json` (from OpenID Connect Discovery 1.0 §4.2 example, issuer/endpoints templated with the test server URL), `token_response.json` (OIDC Core §3.1.3.3 example, `id_token` replaced by the signed one), `error_response.json` (RFC 6749 §5.2). Never the network.
- Table-driven tests for AC4 (one row per failure), fake clock for flow expiry and discovery back-off, HTTP tests through `server.New` that follow the `302`/`303` chain by hand (read `Location`, call the mock's `/authorize`, then the callback with the cookie).
- `cmd` tests for AC1 with a fake `getenv` and a temp secret file.

## Questions answered by the maintainer (#42: `A C A A A A A A`)
All are security/auth decisions (CLAUDE.md STOP list). Each has a recommendation; the design and the dependent criteria above assume it.

**Q1 — Where the OIDC settings and the client secret live**
- **A. Env/flags only**, like M3d: issuer, client id, redirect URL, button name, and the secret from `NAVIDOCK_OIDC_CLIENT_SECRET_FILE` (Docker/Unraid secrets) or `NAVIDOCK_OIDC_CLIENT_SECRET`. The secret is never in `auth.json`, the API or exports. Cost: not configurable from the panel.
- **B. From the panel**, stored in `auth.json` (`0600`), the secret write-only through the API (never returned). Fully panel-driven, but anyone signed in (no roles) can repoint login to an IdP they control, and the secret sits in the data dir with backups.
- **C. Panel for non-secret fields, secret from env/file.** Splits the setup across two places; the panel can still repoint the issuer.
- **Recommendation: A.** Who signs people in is a host-level trust decision, as for proxy headers (ADR 0013 Q5 = B).

**Q2 — How an OIDC identity maps to a NaviDock user**
- **A. Match an existing local user by a claim** (`preferred_username`, lower-cased; configurable claim). No linking step, but OIDC Core §5.7 says only `iss`+`sub` is stable and unique; on IdPs where people choose their own username, anyone could take over a local account of the same name.
- **B. Any identity the IdP accepts is signed in without a local account** (like M3d proxy users), optionally limited by `NAVIDOCK_OIDC_ALLOWED_GROUPS` / `_ALLOWED_EMAILS`. Matches proxy auth, but with a public IdP (Google) everyone in the world with an account becomes an editor unless the allow-list is set; sessions must store non-local users.
- **C. Explicit link:** a signed-in local user links their identity (`iss`+`sub`) once; only linked identities can sign in; unlinked → refused. Needs a link step in the UI, but nobody gets in without a NaviDock account and an owner who approved it.
- No option auto-creates passwordless local users: with no roles every new user could edit and manage users (ADR 0013 Q1).
- **Recommendation: C.**

**Q3 — Password login when OIDC is configured**
- **A. Both always available.** Password login stays the recovery path when the IdP is down.
- **B. Setting/env to turn password login off** (e.g. `NAVIDOCK_OIDC_ONLY=true`), with `-reset-auth` as recovery. Stronger for IdPs with MFA, but an IdP outage locks everyone out until someone edits the host.
- **C. Password login off for linked users only.** Per-user rule, more states to test.
- **Recommendation: A** for M3e; B can be added later without changing the design.

**Q4 — The redirect URL (where the IdP sends the browser back)**
- **A. Explicit `NAVIDOCK_OIDC_REDIRECT_URL`**, required, must be https (loopback excepted) and end in `/api/auth/oidc/callback`; it must equal what is registered at the IdP.
- **B. Derived per request** from `Host` (already limited by allowed hosts) and the scheme (TLS or a trusted proxy's `X-Forwarded-Proto`). Zero config, but the IdP must allow every derived form, and a forged `Host` on an allowed name can change it.
- **C. Derived, but only if it is in a configured list.** Same config burden as A, more code.
- **Recommendation: A** (exact match is what RFC 9700 §2.1 asks the IdP to enforce; NaviDock should not guess it).

**Q5 — Protecting the round trip (state, nonce, PKCE)**
In every option PKCE S256, `state` and `nonce` are always used, single use, valid 10 min.
- **A. Kept in server memory**, bound to the browser by an `HttpOnly`, `SameSite=Lax` cookie carrying the `state`; table capped at 100 flows. A restart during a login just asks to retry.
- **B. In a signed and encrypted cookie** with a key in the data dir. Stateless, survives restarts, but adds a key file and encryption code.
- **C. In a plain `HttpOnly` cookie.** Simplest; the PKCE verifier and nonce sit in the browser, which weakens PKCE against a leaked cookie jar.
- **Recommendation: A.**

**Q6 — Which issuers and tokens are accepted**
In every option: exactly one configured issuer, discovery issuer must match exactly, signature algorithms only as advertised by the IdP (never `none` or HMAC), `aud` must contain the client id, `azp` checked when several audiences, nonce required, 10 s per IdP call, private LAN addresses allowed (link-local and cloud metadata refused, as for integrations).
- **A. https issuer and redirect URL only** (loopback excepted).
- **B. A, plus `NAVIDOCK_OIDC_ALLOW_HTTP=true`** to accept a plain-http issuer on the LAN (tokens and the client secret travel unencrypted on the LAN).
- **C. http allowed without a flag.**
- **Recommendation: A** (homelab IdPs are normally served through the same TLS proxy as everything else).

**Q7 — Session after an OIDC login, and sign-out**
- **A. A normal NaviDock session** (7 days idle / 30 days max, ADR 0013 Q4); all IdP tokens discarded after the check; "Sign out" ends only the NaviDock session. Disabling someone at the IdP takes effect at their next sign-in, or at once by unlinking them (which ends their sessions), resetting their password or deleting them in NaviDock.
- **B. A + RP-initiated logout:** "Sign out" also redirects to the IdP's `end_session_endpoint`.
- **C. Keep the refresh token** (encrypted at rest) and end the session when the IdP refuses a refresh. Closest to the IdP's view, but stores long-lived IdP credentials.
- **Recommendation: A.**

**Q8 — Client type**
- **A. Confidential client only:** the secret is required (Authentik, Keycloak, Authelia, Google all issue one).
- **B. Secret optional:** without one NaviDock acts as a public client protected by PKCE only.
- **Recommendation: A** (RFC 9700: a server-side app can keep a secret, so it should).

## Risks / open questions
- If Q2 = B, sessions need a `source` and non-local names, M3c's deletion rules do not cover them, and AC5–AC7 are rewritten before implementation (ADR 0020 says which bullets).
- A restart between redirect and callback loses the pending flow (Q5 = A): the user sees "expired, try again".
- The pending table is reachable by anyone (public `GET`); the cap of 100 bounds memory, and eviction can at worst make someone retry a login.
- Clock skew with the IdP: go-oidc checks `exp` with no leeway; tokens are used immediately after issue, so skew only matters past their lifetime (usually 5–60 min). Documented in the README.
