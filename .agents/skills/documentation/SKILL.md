---
name: documentation
description: Maintain NaviDock's documentation end to end - README, the docs site in docs/, screenshots, recordings and diagrams - and keep it true to the code. Use when a change is user-visible, when asked to write, update, restructure or review docs, to add a page, or to regenerate docs media. Entry point that calls documentation-audit, visual-documentation and documentation-review.
compatibility: Needs Go, Node 22 and Python 3 as the repository does; ffmpeg only for recordings; Docker only for the external link check.
metadata:
  adr: "0054, 0055, 0056"
---

# Documentation

The human-readable version of this workflow is `docs/about/documentation.md`. Read it once; this skill is the procedure.

Rules that never bend:

- **The code is the source of truth.** Never document a feature, option, flag, variable, route, limit or number you have not seen in the code or a test. The roadmap describes plans, not features.
- **Do not touch application code** in a docs task. If the code looks wrong, say so in the report.
- **One place per fact**; link instead of repeating.
- **The Markdown must read well on GitHub and on the site.** No content tabs, no admonitions; GitHub alerts only in `README.md`.

## Procedure

1. **Scope.** Run `git status --short` and `git diff main...HEAD --stat`. Decide which case this is:
   - a code change needs its docs: go to 2 with the changed packages;
   - a docs request (new page, rewrite, restructure): go to 2 with the topic;
   - media only: use the `visual-documentation` skill, then go to 6.
2. **Audit.** Use the `documentation-audit` skill on the scope. It returns facts with `file:line` evidence and the gaps. Do not write before you have it. For a wide scope, run it in a subagent so only the report comes back.
3. **Plan the pages.** Use the table in `references/writing-guide.md` to pick the page that owns each fact. Prefer editing an existing page. Add a page only when a topic has no owner; a new page needs:
   - an entry in the `nav` of `zensical.toml`;
   - for `docs/user/`, a row in `docs/user/README.md` (a test checks it);
   - for an ADR, a row in `docs/adr/README.md` (a test checks it).
4. **Write.** Follow `references/writing-guide.md`. Verify every command by running it or reading the Makefile; verify every UI label against `web/src/lib/i18n/en.json`.
5. **Illustrate.** If a screen changed or a flow is easier to see than to read, use the `visual-documentation` skill (screenshot, recording or Mermaid diagram). Every image needs alt text that says what it shows.
6. **Validate.** Run, in this order, and fix what fails:

   ```sh
   go test ./internal/docscheck/ ./internal/plugin/ ./cmd/navidock/   # links, anchors, images, coverage
   cd web && npm run lint:docs                                       # Markdown structure
   make docs            # Windows: .venv-docs/Scripts/zensical build --clean --strict
   cd web && npm run docs:check                                      # the built site in a browser
   ```

   `make docs-validate` runs all four where `make` exists. `make docs-links` (external links, Docker) is optional and must not block.
7. **Review.** Use the `documentation-review` skill, in a fresh subagent when possible, and fix its findings.
8. **Hand over.** Conventional Commit (`docs: …`), a pull request, never a push to `main`. In the report, list pages changed, media regenerated, checks run with their result, and anything you could not verify.

## Things that go wrong

- A `<placeholder>` outside backticks disappears when rendered. Write it in backticks or as `&lt;placeholder&gt;`.
- Renaming a heading breaks links to its anchor; the Go test names them.
- A file in `docs/images/` that no page uses fails the tests: delete it or reference it.
- The site is published only by a release (ADR 0055). Do not add a workflow that publishes from `main`.
- `make` does not exist on Windows: each Makefile target shows the command to run instead.
- The docs virtualenv is created by `make docs`; on Windows: `python -m venv .venv-docs`, then `.venv-docs/Scripts/pip install --require-hashes --only-binary :all: -r .github/docs/requirements.txt`.
