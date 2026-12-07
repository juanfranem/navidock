# M3e2 — Auth: OIDC login (UI) 🔒

Architecture: [ADR 0020](../adr/0020-oidc-login.md). Server API: [M3e1](m3e-oidc-login.md); its open questions Q1–Q8 apply here too (this spec assumes the recommended answers, mainly Q2 = C linked accounts and Q3 = A both logins).

## Goal
Users see a "Sign in with <name>" button on the login page, understand why an SSO attempt failed, and can link or unlink their own account to the provider from the user menu.

## Scope
- In: `#lib/api/auth.ts` additions, the SSO button on `/login`, `sso_error` / `sso=linked` messages, "Single sign-on" entry in the user menu (link / unlink), en/es strings, Playwright with intercepted API.
- Out: configuring OIDC from the panel (Q1 = A: host only); showing other users' link state in "Users & login" (not needed: each user links their own account).

## Acceptance criteria
- [x] AC1 (Vitest) *(independent)*: `getSession` parses `sso` (`{name}` or `null`, `null` when missing) and `user.linked` (false when missing); `linkSSO()` maps `200 {"url"}` → `{ok, url}`, `401` → `unauthenticated`, `404` → `not_configured`; `unlinkSSO()` maps `204`/`401`/`404`. `ssoLoginURL(next)` builds `/api/auth/oidc/login?next=` from `safeReturnPath(next)`.
- [x] AC2 (Playwright) *(independent)*: with `sso` set, `/login` shows a "Sign in with <name>" link (a plain `<a href>` to `ssoLoginURL(next)`, so no JS navigation is needed) below the password form; with `sso:null` it is absent. The password form stays (Q3 = A).
- [x] AC3 (Playwright) *(independent)*: `/login?sso_error=<code>` shows a translated message for each code (`expired`, `denied`, `failed`, `not_linked`, `already_linked`, `login_disabled`, `unavailable`, unknown → generic); the message for `not_linked` says to sign in with a password first and link the account from the user menu. The query parameter is removed from the address bar after it is shown.
- [x] AC4 (Playwright): signed in with a session and `sso` set, the user menu shows "Link single sign-on" when `linked` is false and "Unlink single sign-on" when true; it is hidden for proxy users and when `sso` is null. Link calls `POST /api/auth/oidc/link` and navigates to the returned `url`; unlink asks to confirm, calls `DELETE` and updates the menu. `/?sso=linked` shows a status message; `/?sso_error=already_linked` shows its error on the dashboard.
- [x] AC5: every new string in `en` and `es` (parity test); lint, check, unit and e2e pass; initial JS size reported (target: < 1 kB gzip growth, the link/unlink code loaded with the user menu); `ui-verifier` passes. — *Done: en/es strings, lint, check, Vitest, Playwright; initial JS 58.0 kB gzip (about +1.0 kB, after the review fixes). `ui-verifier` passed on PR #50 (en/es, light/dark, desktop and 375 px).*

## Design notes
- The SSO button is a link, not a `fetch`: the browser must follow the `302` to the IdP itself.
- Error and status messages come from the query string only as a code looked up in the i18n table; the raw value is never rendered.
- Link/unlink live in the existing user menu component; no new route, no new dependency. The link/unlink calls (`#lib/auth/sso.ts`) load when the item is chosen, and the dashboard notice (`SSONotice.svelte`) only when the address has `sso` or `sso_error`, to keep the initial JS growth under 1 kB.
- PR review (#50): "Users & login" shows "single sign-on linked" next to linked users and, for other users, an "Unlink single sign-on" button (confirm, then `DELETE /api/auth/users/{name}/oidc`; it signs them out). Your own link is removed from the account menu. `too_many_attempts` has its own sign-in page message. With these strings the initial JS is 58.0 kB gzip, about +1.0 kB over the pre-M3e2 build.
- Unlink confirms with the browser's `confirm()`, as removing a user does in "Users & login". A `503` from `POST /link` shows the "provider cannot be reached" message.

## Security considerations
- No secrets or tokens reach the browser; the only new data is `sso.name` (rendered as text).
- `next` passes `safeReturnPath` before building the SSO URL; the server validates it again.

## Test strategy
- Vitest for the API client and URL builder.
- Playwright intercepts `/api/auth/session`, `/api/auth/oidc/link` (no real IdP in e2e); the SSO link's `href` is asserted rather than followed.

## Risks / open questions
- If Q2 is not C, AC4 changes (no link step) and the `not_linked` message is replaced by the answer's equivalent.
