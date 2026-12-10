# 0088 — A `/settings` page that edits the same draft as edit mode

Status: proposed (M22e, M22f).

## Context
Everything that is not a board lives behind a row of toolbar buttons in edit mode, each opening a modal dialog: Dashboard settings, Theme, Custom CSS, Users & login, Connections, Plugins; the header adds Export config and Import config. Ten buttons before the user sees a card.

Two kinds of saving exist today and both must survive:
- **Draft edits.** Dashboard settings, theme, custom CSS and connections change the editor's draft (`editMode.editor`, module state) and are written by the toolbar's **Save**, with one ETag check and one list of validation problems.
- **Immediate saves.** Users & login and Plugins call their own endpoints and never touch the draft (credentials and plugin code do not travel with the config).

Who may open them is decided in one place, `canEdit(session)` in `web/src/lib/auth/rules.ts` together with `!configState.redacted` (the guest copy is never edited, ADR 0049); the Plugins button also needs a signed-in user. Those client checks only hide buttons: the server checks every write.

## Options
1. **Keep the dialogs**, group the buttons under one "Settings" menu. Small, but the dialogs stay cramped (the connections list for 60 services, the theme editor) and cannot be linked to.
2. **A `/settings/<section>` route that works on the edit draft.** Opening it enters edit mode; draft sections are saved by the same Save; immediate sections work as today.
3. **A settings page that saves each section by itself**, outside edit mode. A second way to write the config: two ETag flows, and a conflict with any open draft.

## Decision
Option 2.

### Routing
- `web/src/routes/settings/[section]/+page.svelte`, sections `general`, `appearance`, `users`, `connections`, `plugins`, `css`; `/settings` and an unknown section go to `general`. A side menu on wide screens, a row of tabs under 40rem.
- No server route is added: the Go static handler already answers every path without a file extension with `index.html`, and boards live under `/b/`, so no board slug can collide.
- The route's code is its own lazy chunk; the initial JavaScript does not grow beyond one header link.

### Access: the existing checks, nothing new
- The header shows **Settings** under exactly the condition that shows **Edit** today: `canEdit(sessionState.current) && !configState.redacted`. The Plugins entry keeps its extra condition (a signed-in user), the Connections entry its own (some integration has a connection).
- The page applies the same condition once the session and the config have loaded; when it is false it goes to `/`. A visitor who must sign in never gets that far: the layout already sends them to `/login?next=…`, and the layout's existing effect closes the editor when the session ends.
- The server is not changed. `PUT /api/config`, the auth, connection-secret and plugin endpoints keep their own checks; the page shell and its chunks are the same public static files as the rest of the interface and contain no data.

### One draft, one Save
- Entering `/settings/*` calls `startEditing()` when no editor is open. The editor is module state, so going between a board and the settings keeps the draft, the pending connection secrets and the `beforeunload` guard.
- The Save/Cancel buttons, the validation problems, the "secret not saved" and conflict messages move out of `EditBoard.svelte` into a shared `SaveBar.svelte`, shown by both the board editor and the settings page.
- General, Appearance, CSS and Connections edit the draft directly (no per-dialog **Apply**): the theme is previewed live because the layout already applies the draft's theme. Users & login and Plugins keep saving at once and say so in their panel.
- After a successful Save on the settings page the user stays there (a fresh editor is opened). Leaving the settings for a board keeps edit mode on only when the draft has unsaved changes; with a clean draft the editor is closed, so opening Settings and going back does not leave the user in edit mode by surprise.
- A save that needs the page reloaded (`configState.needsReload`, the "load icons from other sites" setting) reloads before a new editor is opened.

### What moves
| Section | Content | Saved by |
|---|---|---|
| General | "Load icons from other sites", Export config, Import config | Save (export/import act at once, as today) |
| Appearance | the theme editor, theme import/export | Save |
| CSS | custom CSS | Save |
| Users and login | `LoginDialog` + `UsersPanel` content | at once |
| Connections | the connections list and form | Save |
| Plugins | `PluginsDialog` content | at once |

Board, section and card forms stay in edit mode: they are about the board on screen. The edit toolbar keeps the board tools, a **Settings** link, and the save bar. The "Key missing" button of a card goes to `/settings/connections?open=<connection id>`, replacing `editMode.openConnections`.

M22e ships the page with General, Appearance and CSS; M22f moves the other three. Between the two the toolbar still has three dialog buttons next to the Settings link, which is consistent on its own.

## Consequences
- Settings can be linked to and bookmarked, and have room to grow (the connections grid of M22g).
- `EditBoard.svelte` loses six dialogs and the save logic; the dialog components are split into a panel (the content) and, while still needed, a thin dialog around it.
- Every e2e test that opens one of the six dialogs changes its first steps; a helper `openSettings(page, section)` in `web/e2e/helpers.ts` keeps that in one place.
- The user guide pages that say "**Edit** → **Theme**" and the like, and the screenshots `theme-editor.png`, `users-login.png`, `connections.png`, `plugin-preview.png`, change with the section that moves.
