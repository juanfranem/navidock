# 0020 — OIDC login (M3e)

Status: accepted. The maintainer answered the security questions in [#42](https://github.com/juanfranem/navidock/issues/42) on 2026-12-07 with `A C A A A A A A`, the recommended options; the parts marked *(pending Qn)* below hold as written:
- **Q1 = A**: settings from env/flags only; the client secret from `NAVIDOCK_OIDC_CLIENT_SECRET_FILE` or `NAVIDOCK_OIDC_CLIENT_SECRET`, never in `auth.json`, the API or exports.
- **Q2 = C**: explicit link: a signed-in local user links their identity (`iss` + `sub`) once; only linked identities can sign in. No user is created automatically.
- **Q3 = A**: password login always stays available.
- **Q4 = A**: explicit `NAVIDOCK_OIDC_REDIRECT_URL`, required, https (loopback excepted), ending in `/api/auth/oidc/callback`.
- **Q5 = A**: state, nonce and PKCE verifier in server memory (≤ 100 flows, 10 min, single use), bound to the browser by an `HttpOnly`, `SameSite=Lax` cookie.
- **Q6 = A**: one https issuer (loopback excepted), exact issuer match, advertised asymmetric algorithms only.
- **Q7 = A**: an ordinary NaviDock session; IdP tokens are discarded; sign-out ends only the NaviDock session. Unlinking a user (by themselves or by any other signed-in user) ends that user's sessions, except the caller's own current one; a password reset by another user also removes the link.
- **Q8 = A**: confidential client only: the secret is required.

## Context
ADR 0013 Q6 = B (#28): OIDC built in with [`github.com/coreos/go-oidc/v3`](https://pkg.go.dev/github.com/coreos/go-oidc/v3/oidc) and [`golang.org/x/oauth2`](https://pkg.go.dev/golang.org/x/oauth2). It must fit ADR 0012: users and settings in `auth.json`, hashed session tokens in `sessions.json`, the access gate with public/read/write classes, no roles (every signed-in user can edit), login off by default. M3d already accepts users named by a trusted proxy header (env/flag only, no local account). M3c (manage users) adds local users with Argon2id hashes, user deletion and password reset.

Primary sources: [OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) (§3.1 code flow, §3.1.3.7 ID token validation, §5.7 "only `iss` + `sub` is a stable identifier", §15.5.2 nonce), [OpenID Connect Discovery 1.0](https://openid.net/specs/openid-connect-discovery-1_0.html) (§4.3 issuer must match exactly), [RFC 7636 PKCE](https://www.rfc-editor.org/rfc/rfc7636), [RFC 9700 OAuth 2.0 Security BCP](https://www.rfc-editor.org/rfc/rfc9700) (§2.1.1: PKCE for confidential clients too; exact redirect URI matching; §4.4 mix-up), go-oidc v3 docs (discovery in `NewProvider`, `IssuerMismatchError`, `Verify` checks signature/`iss`/`aud`/`exp` but **not** the nonce, `RemoteKeySet` caches keys and refetches on an unknown key id, `ClientContext` for a custom `http.Client`), oauth2 (`GenerateVerifier`, `S256ChallengeOption`, `VerifierOption`, `oauth2.HTTPClient` context key).

Prior art: Homarr 1.x ([SSO docs](https://homarr.dev/docs/advanced/single-sign-on/)) configures OIDC by environment variables (issuer, client id, client secret, scopes, `AUTH_OIDC_AUTO_LOGIN`), keeps credentials login available alongside, and maps groups to permissions; Glance has no OIDC; Dashy's OIDC is client-side only, which its own docs rate as not secure for private content ([docs](https://dashy.to/docs/authentication)).

## Options

### Where the OIDC flow runs
1. **Server-side authorization code flow + PKCE** (go-oidc + oauth2 in the Go binary; the browser only follows redirects). The client secret never reaches the browser; the result is the same session cookie as password login.
2. **Browser-side flow** (SPA library, tokens in the browser, sent to the API). New frontend dependency (budget), tokens in JS reach, and the server must still verify each token.
3. **Only via a proxy** (oauth2-proxy + M3d header). Already possible today; does not satisfy Q6 = B.

### When the provider is discovered
1. **At startup**, failing startup if the IdP is down. A homelab boots the dashboard and the IdP together (often the IdP's container starts later), so NaviDock would crash-loop.
2. **Lazily on the first SSO request**, cached after success, retried on the next request after a failure. Startup never depends on the IdP; a misconfigured issuer shows up as a login error and a log line.
3. **Lazily + background refresh of the discovery document.** Nothing needs it: endpoints rarely change and go-oidc already refetches JWKS on an unknown key id.

### How the flow state (state, nonce, PKCE verifier) is kept between redirect and callback *(pending Q5)*
1. **Server memory**, keyed by `state`, bound to the browser by a short-lived `HttpOnly` cookie carrying the same `state`; single use, 10 min, capped table.
2. **Signed + encrypted cookie** (key in the data dir). Stateless, but a new key file and crypto code.
3. **Plain cookie** with state/nonce/verifier. Simplest, but the verifier sits in the browser.

### How OIDC identities reach the session store *(pending Q2)*
1. **Linked local accounts:** a signed-in local user links one OIDC identity (`iss` + `sub`) to their account; the callback signs in as that local user. `sessions.json`, `alive()` (user must exist), deletion and the gate stay unchanged.
2. **Sessions for non-local users:** sessions gain a `source` and a display name; `alive()` must accept users that are not in `auth.json`. Touches every session path and M3c's deletion logic.
3. **Auto-created local users** with no password hash. Every IdP account becomes a full editor (no roles) and a passwordless local user.

## Decision
- **Flow: option 1**, server-side code flow, `response_type=code`, default query response mode (so the `SameSite=Lax` flow cookie is sent on the top-level redirect back), scopes `openid` plus what Q2 needs (`openid` alone for linked accounts). **PKCE S256 is always sent**, also for confidential clients (RFC 9700 §2.1.1), together with `state` and `nonce`.
- **Discovery: option 2**, lazy and cached. One `*oidc.Provider` per process behind a mutex; a failed discovery is not cached, but retries are spaced at least 30 s apart so a down IdP is not hammered by reloads. go-oidc's exact issuer match is kept (no `InsecureIssuerURLContext`).
- **Outbound client:** the existing `internal/outbound` client (no proxy env, link-local and cloud-metadata addresses refused after DNS, TLS ≥ 1.2, per-phase timeouts) passed through `oidc.ClientContext` and `oauth2.HTTPClient`, with a 10 s deadline per call. Private LAN addresses are allowed, as for integrations (ADR 0018): IdPs like Authentik or Keycloak usually live on the LAN. go-oidc and oauth2 read whole response bodies, so the client's transport is wrapped to cap every IdP response body at 1 MiB (a small `RoundTripper` in `internal/auth`; `outbound.NewClient` has no body cap of its own).
- **Flow state: option 1** *(pending Q5)*. `internal/auth/oidc.go` keeps `pending map[state]{nonce, verifier, mode, linkUser, expires}`; at most 100 entries, oldest evicted, expired ones pruned on insert. The cookie `navidock_oidc` (`HttpOnly`, `SameSite=Lax`, `Path=/api/auth/oidc/`, `Max-Age` 600, `Secure` by the same rule as the session cookie) carries the `state`; the callback requires cookie value == query `state`, then removes the entry before anything else (single use) and clears the cookie.
- **Identities: option 1** *(pending Q2)*. `auth.json` users gain an optional `"oidc":{"iss","sub"}` (`omitempty`). The file version stays 1: a file without links is byte-for-byte the same as today, and an older binary refuses a file with links loudly (unknown field = startup error, never "login off"), which is the safe direction. One identity links to at most one user. Unlinking (which also ends that user's sessions), a password reset by another user, deleting the user, or reconfiguring a different issuer ends the mapping (a link only matches when `iss` equals the configured issuer).
- **Sessions:** an SSO login creates an ordinary session (`newSession(name)`), same cookie, same 7-day idle / 30-day max lifetime; ID, access and refresh tokens are discarded after verification *(pending Q7)*. `GET /api/auth/session` reports `"source":"session"` for them as for password logins.
- **HTTP contract** (all under `/api/auth/oidc/`):
  - `GET /api/auth/oidc/login?next=<path>` — public. `302` to the authorization endpoint, sets `navidock_oidc`. `next` passes `safeReturnPath` rules (same-site path only) and is kept in the pending entry, never echoed from the callback query.
  - `GET /api/auth/oidc/callback?code&state` (or `?error&state`) — public (the browser arrives from the IdP with no session). Always answers `303` to a UI page: on success to `next` (login) or `/?sso=linked` (link); on failure to `/login?sso_error=<code>` or `/?sso_error=<code>` with codes `expired` (no/unknown/used state, cookie mismatch), `denied` (IdP returned `error`), `failed` (exchange or token verification failed; details only in the log), `not_linked`, `already_linked`, `login_disabled`, `unavailable` (discovery failed).
  - `POST /api/auth/oidc/link` — fixed class *write* (needs a signed-in **local session**, not a proxy header user; JSON body `{}`; cross-origin protected). `200 {"url"}` + `navidock_oidc` cookie; the UI navigates to `url`. A `GET` would let another site start a link for the victim and attach the attacker's IdP account (link CSRF), so linking is never started by a `GET`.
  - `DELETE /api/auth/oidc/link` — fixed *write*, local session only: unlinks the caller and ends their other sessions. `204`.
  - `DELETE /api/auth/users/{name}/oidc` — fixed *write*, any signed-in user (also a proxy user), audited: removes that user's link and ends their sessions (the caller's own current one stays). `GET /api/auth/users` reports `linked` per user, so links are never invisible to others.
  - `GET /api/auth/session` gains `"sso":{"name":string}|null` (present when OIDC is configured; `name` is the button label) and `user.linked: bool` for session users.
  - When OIDC is not configured, every `/api/auth/oidc/*` route answers `404 sso_not_configured`; routes are always registered so the route-table test lists them with their class.
- **Callback checks**, in this order: login is on (`login_disabled` otherwise); state/cookie as above; `error` param → `denied`; code exchange with the PKCE verifier; `id_token` present; go-oidc `Verify` (signature with the provider's advertised algorithms, `iss`, `aud` contains client id, `exp`, with the injected clock); `nonce` equals the pending nonce; `azp` equals client id when there are several audiences; then the mapping (`not_linked` / `already_linked`). Callback failures are logged with the code and the client IP, not counted by the password throttle (a code is single use and bound to the IdP login).
- **Configuration** *(pending Q1, Q4, Q6, Q8)*: env/flags only, like M3d: `NAVIDOCK_OIDC_ISSUER`, `NAVIDOCK_OIDC_CLIENT_ID`, `NAVIDOCK_OIDC_CLIENT_SECRET_FILE` (or `NAVIDOCK_OIDC_CLIENT_SECRET`), `NAVIDOCK_OIDC_REDIRECT_URL` (exact, must end in `/api/auth/oidc/callback`), `NAVIDOCK_OIDC_NAME` (button label, default "SSO"). Validated at startup: all of issuer, client id, secret and redirect URL or none (a partial set is a startup error naming the missing one); https issuer and redirect URL except loopback hosts.
- **Code layout:** `internal/auth/oidc.go` (`OIDC` type: config, lazy provider, pending table, `Start(mode, linkUser, next) (url, state)`, `Finish(ctx, state, code) (Identity{Iss, Sub}, pending, error)`), `internal/auth/store.go` (`LinkOIDC`, `UnlinkOIDC`, `UserByOIDC`; links removed by `DeleteUser`), `internal/server/oidc.go` (handlers), `internal/auth/oidctest` (mock provider for tests, not imported by production code).
- **Split:** M3e1 server (this ADR + spec), M3e2 UI (button on `/login`, error messages, link/unlink in the user menu). Each ships on its own: after M3e1, SSO works by opening `/api/auth/oidc/login` and linking via the API; M3e2 adds the panel.
- **Dependencies:** `github.com/coreos/go-oidc/v3` (brings `github.com/go-jose/go-jose/v4` for JWS) and `golang.org/x/oauth2`, decided by ADR 0013 Q6 = B. Tests sign tokens with `crypto/rsa` + `crypto/ecdsa` from the standard library (a 30-line JWS helper in `oidctest`), no extra test dependency.
- **Not in M3e:** group/claim-based roles, several providers at once, RP-initiated logout, back-channel logout, refresh tokens, `form_post` response mode, dynamic client registration. Nothing in the roadmap needs them.

## Consequences
- Password login, proxy header auth and sessions keep working unchanged; with no OIDC env set, nothing changes except new `404` routes.
- An IdP outage only breaks SSO, never startup or password login.
- Linked accounts keep "every user is a local account" true, so M3c's list/delete/reset and the "last user" rule apply as they are; a deleted user's link disappears with them.
- The mock provider in `internal/auth/oidctest` is reusable by later auth work; all tests run against `httptest.NewTLSServer`, never the network.
- RAM: one provider, a JWKS cache of a few keys and at most 100 pending flows (< 100 kB). Binary grows by go-jose + oauth2 (measured in the PR).
- If Q2 is answered B (non-local users), sessions need a `source` field and the gate/`alive()` change: this ADR's "Identities" and "Sessions" bullets are rewritten then, before M3e1 starts.
