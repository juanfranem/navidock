---
name: documentation-review
description: Independently review NaviDock documentation changes before a pull request - technical accuracy against the code, links, images, navigation, commands, Markdown, diagrams, accessibility and README/site consistency. Use after writing or changing docs, or to judge whether existing docs can be trusted. Read-only; reports findings, does not fix them.
metadata:
  adr: "0054, 0056"
---

# Documentation review

Review as someone who did not write the change. Do not trust the author's summary: read the diff and the code. Read-only; the report goes back to the author.

## 1. Run the checks

```sh
git diff main...HEAD --stat -- '*.md' docs zensical.toml web/screenshots
go test ./internal/docscheck/ ./internal/plugin/ ./cmd/navidock/
cd web && npm run lint:docs
cd .. && make docs                 # Windows: .venv-docs/Scripts/zensical build --clean --strict
cd web && npm run docs:check
```

Report each command as passed or failed with the failing lines. A check you could not run is reported as not run, with the reason.

## 2. Accuracy (the part no tool does)

For every changed or added statement of fact:

- Find it in the code (the table in `../documentation-audit/SKILL.md` says where). A statement with no code or test behind it is a finding.
- Numbers and limits equal the constants in the code. Measured numbers say for which release.
- UI labels equal `web/src/lib/i18n/en.json`.
- Commands exist: `make` targets in the `Makefile`, npm scripts in `web/package.json`, flags in `cmd/navidock/main.go`. Run the cheap ones.
- Nothing from `docs/ROADMAP.md` that is not implemented is described as available.
- Security statements are not weakened: login is off at first, the proxy header rules, what guests see, where keys live.
- A diagram's steps match the code's order.

## 3. Structure and navigation

- A new page is in the `nav` of `zensical.toml`; a new user page in `docs/user/README.md`; a new ADR in `docs/adr/README.md`.
- No fact is now stated in two places with different words.
- The README still fits its job: what NaviDock is, why, how to try it, the login warning, stable versus `main`, links.
- `README.md` and `docs/index.md` agree on the feature list and the install command.

## 4. Media

- Open every new or changed file of `docs/images/` and look at it: real interface, invented data, nothing cut off, readable text, no personal names, addresses or keys.
- Each is produced by a script in `web/screenshots/`; a hand-made image is a finding.
- Alt text says what the image shows, not "screenshot".
- For a recording, look at a few frames (`ffmpeg -ss <second> -i <file> -frames:v 1 frame.png`).

## 5. Reading on both renderers

- On GitHub: no content tabs or admonitions in `docs/`; no `<placeholder>` outside backticks; relative links only.
- On the site (`make docs-serve`, or the built `site/`): the page is in the navigation, headings make a sensible outline, tables fit, diagrams are readable in the dark theme and on a phone.

## Report

```text
Checks: <command>: passed | failed (<lines>) | not run (<why>)
Blocking:
- <file:line> <what is wrong> (evidence: <code path:line>)
Should fix: …
Nits: …
Not verified: <what you could not check>
```

Blocking means false, unsafe, or broken (a wrong fact, a missing warning, a dead link, a failing check). Do not report style preferences as blocking.
