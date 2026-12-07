# M3a — Auth: access-control seam

Architecture: [ADR 0012](../adr/0012-auth-architecture.md). The security choices are open in [ADR 0013](../adr/0013-m3-security-decisions.md); this milestone depends on none of them.

## Goal
Prepare the server and UI for optional login without changing behaviour: every API route has an access class enforced by one gate, the UI can ask whether login is on and reacts to `401`. With no `auth.json` (always, in M3a) everything works exactly as today.

## Scope
- In: shared atomic file writer package; access classes and a gate in `internal/server`; route table test; `GET /api/auth/session`; web session client; `401` handling in the API client and edit mode; en/es strings.
- Out: `auth.json`, users, passwords, cookies, login/logout, `/login` page, settings UI (M3b/M3c); proxy headers (M3d).

## Acceptance criteria
- [x] AC1 (Go): the atomic write helper moves from `internal/config` to a new internal package (e.g. `internal/atomicfile`) with `WriteFile(path string, data []byte) error` (mode `0600`); `config.Store` uses it; existing store tests pass unchanged; a new test checks the mode on POSIX (skipped on Windows) and that no temp file remains after a failed write.
- [x] AC2 (Go): routes are registered with an access class (`public` or `protected`; for protected routes `GET`/`HEAD` = read, other methods = write). A table test lists every `/api/` route with its class and fails if a registered route is missing from it: public `/api/health`, `/api/auth/session`, unknown `/api/*` (404); protected `/api/config`, `/api/status`, `/api/custom.css`, `/api/theme/import`.
- [x] AC3 (Go): `server.Options` gains a gate (`interface { Allow(r *http.Request, a Access) bool }`); nil means allow all. With nil, every existing server test passes unchanged.
- [x] AC4 (Go): with a fake gate denying *write*: `PUT /api/config` and `POST /api/theme/import` → `401 {"error":"unauthenticated"}`, the stored document is unchanged and the theme import makes no outbound request; `GET /api/config` → `200`. With a fake gate denying *read*: `GET /api/config`, `/api/status`, `/api/custom.css` → `401`. Public routes return as today and never call the gate. A cross-site write is still `403 cross_origin` (the gate runs after the cross-origin check).
- [x] AC5 (Go): `GET`/`HEAD /api/auth/session` → `200 {"enabled":false,"user":null}` with `Cache-Control: no-store`; other methods → `405` with `Allow`. *(Fields added by Q1 answers, e.g. `guestView`, arrive in M3b.)*
- [x] AC6 (Vitest): `getSession()` parses the session (and returns `{enabled:false,user:null}` on network failure, so the dashboard still loads); `getConfig`/`putConfig` map `401` to `{ kind: 'unauthenticated' }`.
- [x] AC7 (Vitest/Playwright): a save that gets `401` keeps the draft and edit mode open and shows the translated "Sign in to save changes" message; no reload, no data loss.
- [x] AC8: new strings exist in `en` and `es` (parity test); full Playwright suite passes unchanged; initial JS size reported in the PR.

## Design notes
- `internal/server/access.go`: `type Access int` (`AccessPublic`, `AccessRead`, `AccessWrite`), `type Gate interface{ Allow(*http.Request, Access) bool }`, and a small `routes` helper that registers `pattern → (public bool, handler)` on the API mux and records it for the table test. The gate wraps each protected handler; `Access` is derived from the method.
- Order stays: security headers → allowed hosts → cross-origin protection → (gate per route) → handler.
- `internal/server/session.go`: the session handler takes the gate's view of "enabled / current user"; in M3a it is a constant `{enabled:false,user:null}`. Keep the JSON shape from ADR 0012.
- Web: `#lib/api/session.ts` (`getSession(fetcher)`), `ApiError` gains `{ kind: 'unauthenticated' }`; the edit store maps it to the i18n key `errors.unauthenticated`. The layout does not use the session yet beyond loading it (M3b decides redirects).

## Security considerations
- No behaviour change: the gate allows everything until M3b supplies a real one. No secrets, cookies or new outbound requests.
- Classifying `/api/theme/import` as *write* ensures the server-side fetch (ADR 0011) is behind login once login exists.
- Open decisions Q1–Q6 (ADR 0013) are not touched; AC5's response shape is the only part M3b will extend.

## Test strategy
- Go: table tests through `server.New` with `httptest`, a fake gate recording calls, the existing theme-import fake upstream to prove no outbound request on `401`. Route table test compares registered routes with the expected list.
- Web: Vitest with a stub `fetch` for `session.ts`/`config.ts`; Playwright route interception returning `401` for `PUT /api/config` (AC7).

## Risks / open questions
- If Q1 = A (editing only), the *read* class is simply never denied; nothing in M3a needs to change.
