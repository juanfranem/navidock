# M22e — Settings page: General, Appearance and CSS

## Goal
Settings have their own page with a side menu. General options, the theme and custom CSS are edited there instead of in three toolbar dialogs, and are saved by the same **Save** as the boards.

## Scope
- In: the route `/settings/[section]`, its menu and access check; the shared `SaveBar`; the sections General (icons setting, export and import of the config), Appearance (theme editor, theme import/export) and CSS; a **Settings** entry in the header and in the edit toolbar; the three toolbar buttons and the header's Export/Import buttons removed; user guide and pictures.
- Out (explicitly deferred): Users and login, Connections and Plugins (M22f; their toolbar buttons stay until then); the connections grid (M22g); any change to what a setting does or to the server.

## Acceptance criteria
- [x] AC1: `/settings` and `/settings/<unknown>` show the General section; `/settings/appearance` and `/settings/css` show theirs; the menu marks the current section (`aria-current="page"`) and is a row of tabs under 40rem.
- [x] AC2: the header shows **Settings** exactly when it shows **Edit** (`canEdit` and not the guest copy); with login on and no session, opening `/settings/general` ends on the sign-in page with `next` set, and after signing in the user lands on the section.
- [x] AC3: a visitor on the guest view who opens `/settings/general` is sent to `/` and no editor is started.
- [x] AC4: opening a settings section starts the editor; the page shows the same Save and Cancel as edit mode; Save is disabled until something changed.
- [x] AC5: changing a theme colour on Appearance repaints the page at once, without Apply; **Save** stores it, the user stays on the page and a reload shows it; **Cancel** asks to discard when the draft changed, and leaves to `/` with the saved theme back.
- [x] AC6: a card moved in edit mode and then a visit to Settings and back keeps the move in the draft; Save from either place stores both the move and the setting.
- [x] AC7: leaving the settings for a board with nothing changed leaves the dashboard in view mode; leaving with unsaved changes leaves it in edit mode.
- [x] AC8: a server validation error on save (for example custom CSS over the size limit) is listed by the save bar on the settings page; a stale-copy conflict shows the same reload/overwrite dialog as in edit mode.
- [x] AC9: General holds "Load icons from other sites" and the config export and import, which behave as before; saving a change of the icons setting reloads the page as today.
- [x] AC10: the edit toolbar no longer has Dashboard settings, Theme and Custom CSS; it has a **Settings** link. Initial JS (gzip) is reported and does not grow by more than 1 kB (73.3 kB, was 74.0 kB).

## Design notes
- Decision: [ADR 0088](../adr/0088-settings-page.md) (routing, access, one draft, what moves).
- New: `web/src/routes/settings/+page.svelte` (redirect), `web/src/routes/settings/[section]/+page.svelte`, `web/src/lib/settings/SettingsShell.svelte` (menu + slot), `web/src/lib/edit/SaveBar.svelte` (Save, Cancel, problems, secret failure, conflict dialog; moved out of `EditBoard.svelte`).
- Panels: `GeneralPanel.svelte` (from `SettingsDialog` + `ImportExport`), `AppearancePanel.svelte` (the body of `ThemeDialog`, editing `draft.settings.theme` through `editor.apply`), `CssPanel.svelte` (from `CustomCssDialog`). The three dialog files are deleted.
- The panels are loaded with `import()` from the route so the settings chunk does not pull the board editor's drag-and-drop code, and the other way round.
- Leaving rule: `beforeNavigate` in the settings route; `stopEditing()` only when `!editor.dirty` and the target is not under `/settings`.
- e2e helper: `openSettings(page, section)` in `web/e2e/helpers.ts`.

## Tests
- Vitest: `settings/sections.spec.ts` (section from a path, menu entries for a session: AC1, AC2 conditions as a pure function `visibleSections(session, catalog, redacted)`).
- Playwright: new `settings-page.e2e.ts` (AC1–AC8; `settings.e2e.ts` already holds the remote-icons tests, which now use `openSettings`); `theme.e2e.ts`, `customcss.e2e.ts`, the import/export tests and `auth.e2e.ts` switch to `openSettings` (AC5, AC8, AC9, AC2, AC3).
- ui-verifier: each of the three sections at desktop, tablet and mobile width, light and dark; keyboard path header → menu → first field; the save bar with an error; the theme editor's live preview; `?safe` mode.

## Screenshots
Regenerate `theme-editor.png`, `edit-mode.png`, `dashboard-light.png`, `dashboard-dark.png`, `mobile.png`, `tablet.png` (the header changes); add `settings.png` (General). `demo-theme.gif` is re-recorded (`make docs-media`). Update `docs/user/configuration.md`, `dashboards.md`, `themes.md`, `troubleshooting.md` where they say **Edit** → **…**.

## Security considerations
No new rule and no server change: the page is shown under the condition that shows **Edit** today, and every write still goes through endpoints that check the session themselves ([ADR 0088](../adr/0088-settings-page.md), "Access"). The page shell is public static content like the rest of the interface. No open decision.

## Risks / open questions
- Many e2e files open these dialogs; the helper limits the change, but the PR is test-heavy. If it passes about 1500 changed lines, CSS moves to M22f.
- The reload after changing the icons setting must happen before a new editor is opened (AC9).
