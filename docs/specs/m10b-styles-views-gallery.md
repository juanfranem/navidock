# M10b — Docs: card styles & views gallery for plugin authors

## Goal
A user sees the card styles side by side before choosing one, and a plugin author sees every view a plugin can use, with a picture and the JSON value that produces it.

## Scope
- In: in the user guide, Compact, Tile, Glance (`stat`) and list sections side by side with screenshots; in the plugin guide, a page `docs/plugins/views.md` with one section per host view a plugin may use (screenshot + the exact JSON value + limits); screenshots from the screenshot script; docs tests.
- Out (explicitly deferred): views not yet built (`posters`, `chart`, `gauge`: their milestones add their own section, the test forces it); Spanish screenshots.

## Acceptance criteria
- [x] AC1: `make screenshots` writes `docs/images/styles/<name>.png` for `compact`, `tile`, `stat` and `list-section`, from canned data.
- [x] AC2: `make screenshots` writes `docs/images/views/<view>.png` for every view a plugin may use, each rendered from a JSON value kept in one fixture file per view (`web/screenshots/fixtures/views/<view>.json`).
- [x] AC3: `docs/plugins/views.md` shows, per view, the screenshot and the same JSON as the fixture: a docs test fails when the JSON block in the page differs from the fixture file, so picture and text cannot drift apart.
- [x] AC4: a Go test checks every fixture value with the host checker (`integration.CheckValue` for that view), so every documented example is a valid value.
- [x] AC5: a docs test fails when a view that plugins may use (read from the code, as the M9c reference-table tests do) has no section, no screenshot or no fixture.
- [x] AC6: the user guide shows the four styles side by side with a sentence each on when to use it; `views.md` is in the plugin guide index and the site nav.
- [x] AC7: `make docs-validate` passes; each new image ≤ 60 kB.

## Design notes
Reuse the M10a card-screenshot spec: a view shot is a plugin-shaped card answered from the fixture through the intercepted `/api/integrations` + `/api/values`. The list of plugin views comes from where `internal/plugin` maps shapes to views.

## Security considerations
None: docs and a test-only script; the screenshot guard still blocks every outbound request.

## Risks / open questions
- None.
