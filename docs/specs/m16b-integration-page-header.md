# M16b — Integration page header

## Goal
Every integration page opens the same way: its title, a category line that links back to its section of the catalog, one paragraph, then **Cards**. Setup advice shared by all integrations (an address NaviDock can reach, a key with the least rights, adding it in **Connections**, pressing **Test**) lives in one "Before you connect" block that every page with a connection links to, instead of being repeated.

## Scope
- In: a category line on all integration pages under `docs/user/integrations/`; a `## Before you connect` section in `docs/user/integrations.md`; a link to it from every Connect section that needs a connection; removing text that only repeated it; docs tests; the page template in the docs guide (`docs/about/documentation.md`) and the `new-integration` skill.
- Out (explicitly deferred): logos (no source or licence chosen, see ADR 0070); changes to the Cards, Options, Refresh and guest sections (already checked by `TestIntegrationPages`).

## Acceptance criteria
- [x] AC1: on every integration page the first paragraph after the `# Title` is exactly `**Category:** [<Category title>](../integrations.md#<anchor>)`, where the title and anchor are those of the integration's `Category` in the catalog (the titles already in the docs test). A docs test checks every page against `builtin.All()`, and a problems test shows a wrong or missing line is caught.
- [x] AC2: the next paragraph (the intro) ends with the standard sentence `Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).` A docs test checks every page.
- [x] AC3: `docs/user/integrations.md` has a `## Before you connect` section, placed before "Connections and secrets", covering: an address NaviDock itself can reach (not only your browser), a key or account with the fewest rights the cards need, adding it in **Connections**, and pressing **Test**. A docs test checks the heading exists.
- [x] AC4: for every integration with a connection (`Manifest.Connection` set), the page's `## Connect` section links to `../integrations.md#before-you-connect`; integrations without one ("No connection needed") do not. A docs test checks it. Sentences in Connect sections that only repeated that block are removed; integration-specific advice stays.
- [x] AC5: the integration page template in `docs/about/documentation.md` and `.claude/skills/new-integration/SKILL.md` show the category line, the standard intro sentence and the Before-you-connect link.
- [x] AC6: `zensical build --clean --strict`, `npm run lint:docs` and `npm run docs:check` pass.

## Design notes
- Category line example: `**Category:** [Network](../integrations.md#network)`. Anchors are the slugs Zensical makes from the catalog headings; the test derives them from the same titles it already uses (`Media management (\*arr)` → `#media-management-arr`; `News, weather and calendars` → `#news-weather-and-calendars`). If a slug differs, the built-site check (`docs:check` follows links in strict mode) catches it.
- Keep the shared block short (4 bullets). Each page keeps what only it has: where to find the key, sub-paths, certificates, lock-out warnings.

## Security considerations
None new: docs only. The block recommends least-privilege keys, which matches existing advice.

## Risks / open questions
- None.
