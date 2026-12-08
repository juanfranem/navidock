# M10c — Docs: one page per integration

## Goal
Each integration has its own page: what it shows, how to connect it, which key permissions it needs, its options, how often it refreshes and what guests see.

## Scope
- In: `docs/user/integrations/<id>.md` for every built-in integration, with the same sections in the same order; `docs/user/integrations.md` becomes the overview (connections and secrets, a table linking each page) and keeps its old anchors working; nav, tests.
- Out (explicitly deferred): content about cards that do not exist yet; Spanish pages.

## Acceptance criteria
- [ ] AC1: every integration of `builtin.All()` has `docs/user/integrations/<id>.md` with these `##` sections in order: Cards (screenshots from `docs/images/cards/`, link to the gallery), Connect (steps; "no connection needed" where true), Key permissions, Options (table per card), Refresh, What guests see. A docs test checks the files and the headings.
- [ ] AC2: every card type and every option key of the integration appears as inline code in its page; the refresh time stated equals the card TTL in the manifest (the docs test reads the manifest).
- [ ] AC3: "What guests see" matches the code: a docs test compares a fixed phrase per page with the integration's access policy (private integrations say guests must sign in).
- [ ] AC4: every `##` anchor that `docs/user/integrations.md` had before this milestone still resolves on that page (a short section that links to the new page), so old links keep working; a test pins the list of old anchors.
- [ ] AC5: `TestBuiltinCardsDocumented` and the M10a gallery test are updated to the new layout without losing coverage; the gallery links to the new pages.
- [ ] AC6: pages are in the site nav under "Integrations" and `make docs-validate` passes.

## Design notes
Content is moved, not rewritten: text from the current `integrations.md` sections goes to the new pages; only the missing parts (permissions, refresh, guests) are written new, from the code and the specs.

## Security considerations
None. Key-permission advice repeats what the ADRs decided (dedicated non-admin users, read-only keys).

## Risks / open questions
- None.
