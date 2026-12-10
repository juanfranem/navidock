# 0085 — Roadmap layout: live work, an archive and idea issues

## Context
`docs/ROADMAP.md` held every milestone since M0: a table row and a long paragraph each (326 lines, 54 KB), almost all of it finished. The paragraphs repeated what each spec already says, open leftovers (pfSense, Synology 2FA, private registries) were buried in them, and the `milestone` skill reads the file at the start of every session, so its size was paid again and again.

## Options
1. Keep one file and trim the paragraphs.
2. Move the whole roadmap to GitHub issues and Projects.
3. Keep only live work in `ROADMAP.md`, archive finished milestones as one line each, and keep unplanned ideas as issues.

## Decision
Option 3.
- `docs/ROADMAP.md`: the status table of milestones that are `todo`, `doing` or `blocked`, and a summary of at most a few lines per planned epic. Detail goes to specs and ADRs.
- `docs/roadmap/done.md`: one table row per finished milestone (id, title, spec link), oldest first, plus the "not taken" list.
- Ideas not yet planned: GitHub issues with the `idea` label. One becomes a milestone only when it is added to the roadmap table.
- The `milestone` skill moves a milestone's row to the archive in the PR that finishes it, and drops its paragraph once no row in the epic is left.

Option 2 was not taken: the autopilot resumes from files in the repo, and the docs site publishes the roadmap.

## Consequences
The roadmap stays short whatever the number of finished milestones. Links to old roadmap sections now go to the archive or to the specs. Ideas can be added from the phone without touching the repo.
