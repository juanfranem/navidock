# M22f — Settings page: Users and login, Connections, Plugins

## Goal
The last three toolbar dialogs become sections of the settings page, so the edit toolbar is only about the board.

## Scope
- In: the sections Users and login, Connections (today's list and form, unchanged in content) and Plugins; the "Key missing" button of a card opens the connection on the settings page; the three toolbar buttons removed; user guide and pictures.
- Out (explicitly deferred): the connections grid by service (M22g); any change to the auth, connection or plugin endpoints.

## Acceptance criteria
- [ ] AC1: `/settings/users`, `/settings/connections` and `/settings/plugins` show the content of today's dialogs; the menu shows Plugins only to a signed-in user and Connections only when some integration has a connection, as the toolbar did.
- [ ] AC2: opening `/settings/plugins` without a signed-in user, or `/settings/connections` without any integration that has one, shows General.
- [ ] AC3: Users and login and Plugins say that their changes are saved at once, and work without pressing Save (turning login on, adding a user, installing a plugin from the mocked source).
- [ ] AC4: adding or editing a connection on the page changes the draft and enables Save; the key is sent only on Save, and a "key not saved" failure is shown by the save bar with a link to the connection.
- [ ] AC5: the "Key missing" button of a card opens `/settings/connections?open=<id>` with that connection's form open; `editMode.openConnections` no longer exists.
- [ ] AC6: turning login on from the page while not signed in ends, as today, with the page asking to sign in; signing out on the settings page closes the editor and leaves the page.
- [ ] AC7: the edit toolbar has only board tools, the Settings link and the save bar; `EditBoard.svelte` imports no settings dialog.

## Design notes
- Decision: [ADR 0088](../adr/0088-settings-page.md).
- Panels: `UsersPanel` already exists inside `LoginDialog`; `LoginPanel.svelte` takes the rest of that dialog. `ConnectionsPanel.svelte` is `ConnectionsDialog` without its `FormDialog` wrapper (the per-connection `ConnectionForm` stays a dialog). `PluginsPanel.svelte` likewise from `PluginsDialog`. The three dialog files are deleted.
- `startEditing({ connection })` becomes `goto('/settings/connections?open=…')`; the panel reads `page.url.searchParams`.

## Tests
- Vitest: `visibleSections` cases for Plugins and Connections (AC1, AC2).
- Playwright: `auth.e2e.ts`, `connections.e2e.ts`, `connection-actions.e2e.ts`, the plugin e2e files and `integrations.e2e.ts` ("Key missing") switch to `openSettings`; new cases for AC2, AC5, AC6 in `settings.e2e.ts`.
- ui-verifier: the three sections at desktop and mobile width, light and dark; a long users list; the connection form opened from a card; a plugin preview.

## Screenshots
Regenerate `users-login.png`, `connections.png`, `plugin-preview.png`, `edit-mode.png`; re-record `tour.mp4` and `demo-edit.gif` if they show the toolbar. Update `docs/user/login.md`, `configuration.md`, the plugin and integration pages that say **Edit** → **Users & login**, **Connections** or **Plugins**.

## Security considerations
The sections are shown under the same client conditions as the buttons they replace, and the server's checks on `/api/auth/*`, connection secrets and `/api/plugins/*` are untouched. Secrets keep travelling only in their own request on Save. The `open` query parameter is a connection id matched against the draft; an unknown id opens nothing. No open decision.

## Risks / open questions
- The largest e2e churn of M22 (connections and auth suites). If the PR passes about 1500 changed lines, Plugins moves in a follow-up PR of the same milestone.
