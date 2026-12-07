# M8e — Plugins: Plugins dialog (UI)

Design: [ADR 0021](../adr/0021-external-plugins-architecture.md). Depends on M8d (API). Maintainer answers ([#43](https://github.com/juanfranem/navidock/issues/43)): **Q2 = A, Q3 = B, Q4 = A, Q7 = A**, and Q6 = B: until M4d exists the install and update previews warn that a plugin's text fields are stored in plain text in `config.json` and its export, so API keys should not be typed into them.

## Goal
From the control panel, the owner pastes a GitHub repository URL, reviews what the plugin is and where it will connect, installs it, then adds its cards like any other card; later checks for updates, updates, rolls back or removes it.

## Scope
- In: "Plugins" entry in the settings menu (edit mode), a lazy-loaded `PluginsDialog` (list, add, preview, update, rollback, remove), API client for `/api/plugins…`, catalog reload after any change, `en` + `es` strings, Playwright flows with intercepted APIs, JS size report.
- Out: plugin-provided UI of any kind (Q2 = A); a plugin store/browse page; background update badges (Q7 = B only).

## Acceptance criteria
- [x] AC1 *(Q3)*: the "Plugins" entry is shown only when the session can use plugin routes (Q3 = B: a user is signed in; the entry is hidden otherwise, and a `403 login_required` from the API shows a translated "Sign in to manage plugins").
- [x] AC2 *(independent)*: the dialog lists installed plugins (translated name with `en` fallback, id, version, source as a link to `https://github.com/<owner>/<repo>` opened with `rel="noopener noreferrer"`, and a translated error for broken ones); empty state with a short explanation.
- [x] AC3 *(Q4)*: "Add plugin" takes a repository URL, validates its form client-side (same rules as `ParseSource`, shared cases file `internal/plugin/testdata/source-cases.json` run by Go and Vitest), calls preview, and shows: name, description, owner/repo, version and release date, card types it adds, **every host it will contact** and the SHA-256 (shortened, full on focus), plus a translated warning that plugins come from third parties. "Install" sends that exact `sha256`; `digest_changed` shows "The release changed since the preview; review again".
- [x] AC4 *(independent)*: package problems from `422 invalid_plugin` are listed as translated codes with their paths; API error codes (`source_not_found`, `github_rate_limited`, `id_taken`, `already_installed`, `busy`, `too_many`, `host_too_old`, `unsupported_view`, …) have `en`/`es` messages.
- [x] AC5 *(independent)*: after install, update, rollback or remove, the integration catalog is reloaded, so the new card types appear in the "add card" picker and existing cards of the plugin switch from "not installed" to live values without a page reload (Playwright with intercepted `/api/integrations` and `/api/values`).
- [x] AC6 *(Q7)*: per plugin, "Check for updates" lists newer versions; choosing one shows the same preview, with hosts that are new compared with the installed version highlighted; "Update" sends its digest. "Roll back to <version>" appears when a previous version exists. Nothing is checked automatically.
- [x] AC7 *(independent)*: "Remove" asks for confirmation stating that its cards stay on the dashboard as "not installed"; after removal they show that state.
- [x] AC8 *(independent)*: the dialog is lazy-loaded (dynamic import), so initial JS grows by < 2 kB gzip; the PR reports initial and dialog chunk sizes; keyboard and screen-reader basics as other dialogs (focus trap, labelled controls, `Escape` closes).

## Design notes
- Files: `web/src/lib/plugins/{api.ts,sources.ts}`, `web/src/lib/components/PluginsDialog.svelte` (+ small subcomponents if it exceeds ~300 lines), i18n keys under `plugins.*`.
- Manifest strings (names, descriptions, card labels) come from the catalog/preview `i18n` and are rendered as text only.
- The ui-verifier checks the dialog in light/dark themes and on a narrow screen.

Choices made during implementation:
- **Entry and loading**: the "Plugins" button sits in the edit toolbar after "Users & login" and is shown while `sessionState.current.user` is set (a session or a trusted proxy's user). `PluginsDialog` is loaded with `import()` when opened, with its subdialogs (`components/plugins/`: add, update, preview, error view) and its messages: the `plugins.*` strings live in `web/src/lib/plugins/i18n/{en,es}.json` and are merged into the dictionaries by `addMessages` when that chunk loads (only `edit.plugins` is in the main dictionaries), so the initial JS grows by about 0.1 kB gzip. `MessageKey` includes those keys for type checking.
- **Dialogs**: the list is a read-only `FormDialog`; "Add plugin" and "Check for updates" open nested `FormDialog`s. `FormDialog` gained an optional `applyLabel` so their submit buttons read "Review", "Install" and "Update". Changes go to the server at once (like the users panel); the list is replaced by the change's answer (reloaded after a removal) and then `catalogState.load()` runs.
- **Add**: the repository field is trimmed, then checked by `parseSource` (shared cases file, run by Go and Vitest); an invalid value never reaches the server. Editing the field drops the preview, so Install always sends the digest shown for the source on screen. `digest_changed` drops the preview and asks to review again.
- **Preview** (also for updates): name, description (plain text), repository link, version and date, card types, every host (at most 20, all listed, no truncation needed), SHA-256 shortened to 12 characters with the full value while the read-only field has focus, newer versions refused with their reason, the third-party warning and the Q6 plain-text warning. From the M8c notes, the server adds derived fields to the preview (no host logic in TS): `hostRisks` marks `loopback` (localhost, `*.localhost`, 127/8, ::1), `private` (private, link-local, unspecified and 100.64/10 addresses) and `wide_wildcard` (`*.` + a single label) hosts, and each card says where its request goes (a fixed `host` or its `urlField`) and which other `fields` are sent (path, query or headers), with their labels in `i18n`. The list carries the installed version's `hosts`, so an update preview marks the hosts it adds.
- **Updates**: "Check for updates" asks the server only when pressed (Q7 = A); each newer version has a "Review <version>" button that previews `{source, version}`. "Roll back to <version>" has no confirmation (it is undone by updating again); "Remove" asks with `confirm()` like removing a user.
- **Errors**: every code in the M8d table has an `en`/`es` message (`plugins.error.*`); package problems, refused versions and load errors use `plugins.problem.*`, and a code the UI does not know is shown as it is. `github_rate_limited` with `resetAt` shows the local time to try again.
- **AC5**: the board is not mounted while editing, so values switch from "not installed" to live when the user leaves edit mode (the board polls again on mount), with no page reload.

- **Review fixes (PR #49)**:
  - Rollback and Remove set a `pending` flag; while it is set Check, Roll back and Remove are `aria-disabled` (not `disabled`, so the pressed button keeps focus) and do nothing, since a second rollback would swap back. The rollback notice names the version the server's answer reports as current.
  - Add and Update drop a preview answer that arrives after the field was edited or another version was chosen (a request counter).
  - Sentences and quotes live in the messages (`plugins.fieldName` is “…” in `en`, «…» in `es`); field lists are joined with `Intl.ListFormat`.
  - An update of a plugin with a load error marks no host as new, since its installed hosts are unknown.
  - Host risks also mark names under local-only suffixes (`home.arpa`, `internal`, `local`, `lan`) as `private` and names under `localhost` as `loopback`; `*.` + a single label stays `wide_wildcard`. Under the host list a legend says unmarked hosts are not checked and may still point into the local network.
  - Each previewed card carries `scheme` with its fixed host; the preview shows `http://host` and warns when fields travel over plain http. A card with neither a fixed host nor a url field says where it sends is unknown. `Targets` reuses the host and scheme that `compileURL` stores on the url template.
  - The scrolling preview shows a shadow at an edge while more content is hidden there.

## Security considerations
- No plugin-supplied markup, script, style or image is rendered (Q2 = A); the CSP does not change.
- The preview makes the trust decision explicit (source, hosts, digest); installation always sends the digest the user saw.
- Plugin routes are *write* class (and Q3); the UI hides the entry but the server is the enforcement.

## Test strategy
Vitest for the API client and the source validator (shared cases); Playwright for add → preview → install → card appears, update/rollback, remove, and error states, all with intercepted plugin APIs (no GitHub, no backend plugins); ui-verifier pass.

## Risks / open questions
- Long host lists or descriptions need truncation with "show all"; descriptions are plain text ≤ 500 characters (checked by `plugin.Parse`).

## Notes from M8c
Both done (server-derived fields, see Design notes), each covered by Go and Playwright tests.
- From the M8c security review: the preview marks declared hosts that are loopback, private addresses or wide wildcards (`*.lan`, `*.com`), since a plugin may reach them on ports 80/443 (Q5 = A lets the user approve them).
- The preview shows, per card, which fields are sent to which host (fixed hosts or the card's `url`), so a user sees where a text field typed into a card goes; together with the Q6 plain-text warning.
