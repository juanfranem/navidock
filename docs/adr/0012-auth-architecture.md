# 0012 — Authentication architecture (M3)

Status: accepted for the parts below. The security choices (what login protects, first admin, password hashing, sessions, proxy headers, OIDC) are **open** in [ADR 0013](0013-m3-security-decisions.md); nothing here presumes their answers.

## Context
Since M1a the API is open to anyone who can reach the port, protected only by cross-origin protection (ADR 0005), allowed hosts and strict validation (ADR 0007, #9: "open until M3, README recommends proxy auth"). M3 adds optional login: on/off from the control panel, local users, sessions; optionally proxy header auth and OIDC. Constraints: Go standard library first, idle RAM < 50 MB, JS < 150 kB gzip, existing installs must keep working after upgrade.

Prior art: Glance keeps users in its YAML with password hashes, a secret key for sessions and a 5-failures-in-5-minutes IP block ([docs](https://github.com/glanceapp/glance/blob/main/docs/configuration.md)); Homarr 1.x offers credentials (first user created during onboarding), LDAP and OIDC ([docs](https://homarr.dev/docs/advanced/single-sign-on/)); Dashy rates its built-in login as medium security (server-side only with `ENABLE_HTTP_AUTH`) and offers header auth, OIDC and Keycloak as stronger options ([docs](https://dashy.to/docs/authentication)).

## Options (where auth state lives)
1. **Inside `config.json`** (`settings.auth`, users with hashes). One file, but exporting the dashboard would leak password hashes, and importing a file could switch login off or replace users.
2. **Separate files in the data dir** (`auth.json`, plus session state per ADR 0013 Q4), mode `0600`, never part of `GET /api/config`. Matches the plan in ADR 0003.
3. **SQLite/bbolt.** A dependency and binary format for a handful of users.

## Decision
Option 2, plus the following, which hold whatever ADR 0013 decides.
- **Default off, backward compatible.** No `auth.json` = login off = today's behaviour. Upgrading changes nothing until someone turns login on. `config.json` and its schema version are not touched by M3.
- **Atomic writes shared.** The atomic write helper of `config.Store` (ADR 0003) moves to a small internal package reused by the auth files.
- **Access classes per route.** Every `/api/` route is either *public* or *protected*; for protected routes, `GET`/`HEAD` are *read* and every other method is *write*, unless the route declares a fixed class. A single gate between the cross-origin protection and the handlers decides per request; the handlers stay auth-agnostic.
  - Public: `/api/health` (Docker healthcheck), `/api/auth/session`, `/api/auth/login`, and the unknown-route `404`. The static SPA files are public too: they contain no user data.
  - Read: `GET /api/config`, `GET /api/status`, `GET /api/custom.css`.
  - Write: `PUT /api/config`, `POST /api/theme/import` (an outbound fetch, so it needs a signed-in user), and all user/auth management endpoints (`/api/auth/settings`, `/api/auth/users…`) **for every method, `GET` included**: they declare the fixed class *write*, so a guest allowed to view the dashboard (ADR 0013 Q1) can never list users or read the auth settings.
  - A denied request gets `401 {"error":"unauthenticated"}`. `403 forbidden` is reserved for a future role model. M3b adds `WWW-Authenticate: Session` (a custom scheme: the browser shows no Basic-auth prompt) as RFC 9110 requires for a 401.
  - From M3b the gate is **never nil**: it reads the current auth state on every request, because login can be turned on from the panel while the server runs. A test turns login on at runtime and expects `401`.
- **Middleware order:** security headers → allowed hosts → cross-origin protection → access gate → handler. CSRF protection stays the standard library's `http.CrossOriginProtection` plus JSON-only writes; the session cookie adds `SameSite=Lax` and `HttpOnly` on top. Login and logout are `POST` with JSON bodies, so they get the same protection.
- **HTTP contract** (shapes extended only by fields ADR 0013 adds):
  - `GET /api/auth/session` → `200 {"enabled":bool,"user":{"name":string}|null}`, `Cache-Control: no-store`. The UI reads it on start to decide between dashboard, login page and edit controls.
  - `POST /api/auth/login {"username","password"}` → `204` + cookie; `401 invalid_credentials` (same code for unknown user and wrong password, with the same hashing cost); `429 too_many_attempts` + `Retry-After`.
  - `POST /api/auth/logout` → `204`, session removed, cookie cleared.
  - `GET`/`PUT /api/auth/settings` (on/off and the options ADR 0013 Q1 adds), `GET`/`POST /api/auth/users`, `DELETE /api/auth/users/{name}`, `PUT /api/auth/users/{name}/password`. A change of the user's own password requires the current one. The last user cannot be deleted while login is on.
- **Usernames:** 1–32 characters `[a-z0-9._-]`, stored lowercase, compared case-insensitively.
- **Protected responses** keep `Cache-Control: no-store` (config) or get `private` (custom CSS, today `no-cache`; changed in M3b together with the real gate), so shared caches never store them.
- **UI:** a `/login` route, a user menu (sign out, change password) and a "Users & login" dialog in edit mode. All strings in `en` and `es`. No UI kit, no new frontend dependency.
- **Not in M3:** API tokens for scripts, per-board visibility, read-only roles, LDAP. Nothing in the roadmap needs them.

## Consequences
- Export/import of the dashboard can never leak or change credentials.
- Turning login off later keeps the users; turning it on again restores them.
- New routes in M4+ must pick an access class; a test lists every route with its class so an unclassified route fails CI.
- The first sub-milestone (M3a) can build the gate, the route table and the session endpoint with a gate that always allows, before ADR 0013 is answered.
