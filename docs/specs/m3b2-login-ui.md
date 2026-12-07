# M3b2 — Auth: login page, user menu & login settings (UI)

Architecture: [ADR 0012](../adr/0012-auth-architecture.md); decisions [ADR 0013](../adr/0013-m3-security-decisions.md) (#28). Server API: [M3b1](m3b1-login-backend.md).

## Goal
From the web panel, the owner can turn login on (creating the first admin), choose whether guests can view the dashboard, sign in and out, and change their own password. Visitors who may not view are sent to a sign-in page.

## Scope
- In: `#lib/api/auth.ts` client, a shared session state, `/login` route, header user menu (sign out, change password), "Sign in" button for guests, "Users & login" dialog in edit mode, en/es strings, e2e flow.
- Out: managing other users (M3c), proxy header auth (M3d), OIDC (M3e).

## Acceptance criteria
- [x] AC1 (Vitest): `getSession` also returns `guestView` (false when missing); `login`, `logout`, `getAuthSettings`, `putAuthSettings`, `changePassword` map responses to typed results: `ok`, `invalid_credentials`, `too_many_attempts` (with `retryAfter` seconds), `login_disabled`, `unauthenticated`, `invalid` (field details), `network`.
- [x] AC2 (Vitest): `safeReturnPath(x)` only accepts same-site paths (`/…`, not `//…`, not `/\…`, no scheme); anything else becomes `/`.
- [x] AC3 (Playwright): with login on and guest view off, opening `/` while signed out goes to `/login?next=/`; signing in with the right password returns to the page and shows the dashboard; a wrong password shows a translated error and keeps the typed username; `429` shows the wait in minutes (answered by route interception: real failures would block the test IP).
- [x] AC4 (Playwright): signed in, the header shows the user name with a menu: "Change password" and "Sign out". Sign out returns to `/login` (guest view off) or to the dashboard as guest (guest view on).
- [x] AC5 (Playwright): with guest view on and nobody signed in, the dashboard shows, the Edit and Import buttons are hidden and a "Sign in" link is shown.
- [x] AC6 (Playwright): "Change password" asks current, new and repeat-new; mismatch is caught before sending; a wrong current password shows an error; success closes the dialog with a status message.
- [x] AC7 (Playwright): in edit mode, "Users & login" turns login on: with no users it asks for the admin name, password and repeat; with existing users it asks for one of their name and password; "Guests can view the dashboard" is a checkbox. Applying saves immediately (not part of the dashboard draft) and the header then shows the signed-in user. Turning login off keeps the users.
- [x] AC8: new strings in `en` and `es` (parity test); full Playwright suite passes with login left off between tests; initial JS size reported.

## Design notes
- `#lib/auth/session.svelte.ts`: `sessionState` (`current`, `loaded`, `load()`); `#lib/auth/rules.ts`: `mustSignIn`, `canEdit`, `showSignIn`. The layout loads the session first, redirects to `/login` when `mustSignIn`, and reloads the dashboard whenever who is signed in changes (sign in/out, login on/off).
- `FormDialog`'s `onapply` may be async (server calls); the Apply button is disabled meanwhile. The change-password dialog is loaded with `import()` from the user menu, so the view-only page does not grow.
- The `/login` page renders without the header nav and without loading the config.
- `configState.load()` getting `401` also sends the user to `/login` (session changed in another tab).
- E2E: a helper turns login off through the API with the test's cookie in `afterEach`, so other specs keep running with login off.

## Security considerations
- `next` is validated (AC2) so the login page cannot be used as an open redirect.
- Passwords live only in component state and are cleared after submit; inputs use `autocomplete="username"`, `current-password`, `new-password`.
- No new endpoints or server changes.

## Risks / open questions
- None.
