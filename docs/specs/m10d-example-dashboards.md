# M10d — Docs: example dashboards to import

## Goal
A new user can import a ready-made board (media, home, server) and only fill in addresses and keys.

## Scope
- In: `examples/dashboards/{media,home,server}.json` importable from Import/Export; a docs page `docs/user/examples.md` with a screenshot and the import steps for each; tests.
- Out (explicitly deferred): a gallery inside the app; one-click import from a URL (a security decision); examples for integrations added after this milestone.

## Acceptance criteria
- [x] AC1: each example is a config document at `config.CurrentVersion` that passes `config.ValidateWith` with the built-in registry (Go test over the folder), so a schema bump that forgets them fails CI.
- [x] AC2: no example holds a secret or a real host: connection URLs use `http://<service>.example.lan`-style placeholders, and a test refuses any other host.
- [ ] AC3: importing an example through the UI shows its board with cards in the missing-secret or unreachable state and no error dialog (Playwright imports one file; the others are covered by AC1).
- [ ] AC4: `make screenshots` writes `docs/images/examples/<name>.png` for each example with canned values; the docs image checks pass.
- [ ] AC5: `docs/user/examples.md` has per example: the screenshot, what is on it, a download link (full GitHub raw URL) and the steps (import, open Connections, fill in address and key). Linked from `docs/user/README.md` and the site nav.
- [ ] AC6: `make docs-validate` passes.

## Design notes
The screenshot test seeds the example file itself (not a copy), with values canned per card type from the M10a fixtures.

## Security considerations
Examples must never carry secrets or real addresses (AC2). Import is the existing, already reviewed path.

## Risks / open questions
- None.
