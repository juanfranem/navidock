# M21 — Roadmap: only live work here, done milestones archived, ideas as issues

## Goal
`docs/ROADMAP.md` shows only what is being built and what comes next, so it stays short and cheap to read ([ADR 0085](../adr/0085-roadmap-layout.md)).

## Scope
- In: the new `ROADMAP.md`, the archive `docs/roadmap/done.md`, the `idea` label and issues for leftovers found in the old text, the `milestone` skill, the `architect` agent, `CLAUDE.md` and the docs site navigation.
- Out: changing specs or ADRs of finished milestones.

## Acceptance criteria
- [x] AC1: `docs/roadmap/done.md` has one row per milestone that was `done` in the old table (122), each with a link to its spec, and the "not taken" list.
- [x] AC2: `docs/ROADMAP.md` lists only `todo`/`doing`/`blocked` milestones and is under 60 lines; it links the archive, the `idea` issues and ADR 0085.
- [x] AC3: leftovers that were only written in the old roadmap are `idea` issues: pfSense (#201), Synology 2FA (#202), private registry images (#203), UniFi password sign-in (#204).
- [x] AC4: the `milestone` skill and the `architect` agent say how to archive a finished milestone; `CLAUDE.md` points to the archive and to `idea` issues.
- [x] AC5: the docs site has the archive in its navigation, and `make docs-validate` (or `zensical build --strict` and the doc tests) passes.

## Design notes
The archive was generated from the old table; the old paragraphs are dropped because each spec holds the same detail.

## Security considerations
None: documentation and tooling only.

## Risks / open questions
None.
