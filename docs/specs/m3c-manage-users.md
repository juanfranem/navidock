# M3c — Manage users 🔒

Design: [ADR 0012](../adr/0012-auth-architecture.md) (endpoints, route classes), [ADR 0013](../adr/0013-m3-security-decisions.md) (Q1 = C: every signed-in user can edit, no roles; Q3 = A: Argon2id). Builds on M3b1 (server) and M3b2 (UI).

## Goal
A signed-in user can see who has an account, add users, remove them and set a new password for someone who forgot theirs, from the "Users & login" dialog.

## Scope
- In: `GET`/`POST /api/auth/users`, `DELETE /api/auth/users/{name}`, `PUT /api/auth/users/{name}/password` for another user (no current password), the users list in "Users & login", en/es texts.
- Out: roles or read-only users (not in M3, ADR 0013 Q1); OIDC users (M3e); a host command to set a password (deleting `auth.json` on the host already recovers, see below).

## Acceptance criteria
- [x] AC1 (Go, HTTP): `GET /api/auth/users` (fixed *write* class) → `200 {"users":[{"name"}]}` in file order, `no-store`. While login is off → `409 login_disabled`.
- [x] AC2 (Go, HTTP): `POST /api/auth/users {"username","password"}` → `201 {"name"}` with the normalized (lower-case) name; same name and password rules as the first admin (`422` with `username`/`password` details: `invalid_username`, `username_taken`, `password_too_short`, `password_too_long`). While login is off → `409`.
- [x] AC3 (Go, HTTP): `DELETE /api/auth/users/{name}` → `204`; every session of that user ends at once. Deleting the last user → `409 last_user`; an unknown name → `404 unknown_user`. Deleting yourself works (if you are not the last) and clears your cookie. While login is off → `409 login_disabled`.
- [x] AC4 (Go, HTTP): `PUT /api/auth/users/{name}/password {"new"}` for another user sets their password without the current one and ends all their sessions; for yourself `current` is still required (unchanged from M3b1). Unknown user → `404`; while login is off → `409`.
- [x] AC5 (Go): users added, removed or changed are written atomically to `auth.json` before the change takes effect (a failed write changes nothing), like the other auth changes.
- [x] AC6 (Vitest): API client functions `listUsers`, `addUser`, `deleteUser`, `resetPassword` with their error mapping (`409 last_user`, `404`, `422` details).
- [x] AC7 (Playwright): with login on, "Users & login" lists the users (yours marked "you"); "Add user" with name, password and repeat adds one (field errors as for the first admin); "Reset password" sets a new one for another user (that user can sign in with it, their old password fails); "Remove" asks to confirm and removes the user; removing the only user is not offered. Removing yourself signs you out.
- [x] AC8: every new string in `en` and `es`; lint, check, Go and web tests pass; `security-reviewer` and `ui-verifier` pass.

## Design notes
- `internal/auth`: `Users() []string`, `AddUser(name, password)`, `DeleteUser(name)`, `SetPassword(name, password)`; errors `ErrUnknownUser`, `ErrLastUser`, `ErrLoginDisabled`; `InputError{username, username_taken}`. Hashing happens outside the lock (as in `Enable`); the write goes through `commitAuth`.
- Sessions of a deleted user already stop working (`alive` checks the user exists); `DeleteUser` also removes them from `sessions.json` right away. `SetPassword` removes all sessions of that user.
- Server: `t.writeOnly("/api/auth/users", …)` and `t.writeOnly("/api/auth/users/{name}", …)`; the existing password handler takes `new` alone when `{name}` is not the caller. The caller is the session user or the user named by a trusted proxy (M3d).
- UI: a "Users" part of `LoginDialog.svelte`, shown while login is on (`UsersPanel.svelte`). Changes are sent at once (like the rest of that dialog), not on Apply.

## Security considerations
- Decided by ADR 0013 Q1 = C: there are no roles, so every signed-in user (session or trusted proxy header) can add, remove and reset any user, as they can already turn login off. Asking for the caller's own password again would add nothing while turning login off needs none, and proxy users have no local password.
- User management needs login on (`409` otherwise). While login is off anyone can change everything, but `Enable` still asks for an existing user's password when users exist; allowing a password reset while off would let anyone on the network take that over. A locked-out owner recovers on the host: `navidock -reset-auth` turns login off, and deleting `auth.json` starts again with no users (documented in the README).
- The last user cannot be deleted (ADR 0012), so login on always has someone who can sign in.
- Throttling stays on the login and current-password checks only; these endpoints already need a signed-in user.
- All routes are fixed class *write*, so guests allowed to view never list users.

## Risks / open questions
- None open; the choices above follow ADR 0012/0013.
