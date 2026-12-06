---
name: milestone
description: Run the next NaviDock milestone end to end, autonomously - spec, TDD implementation, verification, PR, agent review, self-merge. Use when the user says "next milestone", "continue the roadmap", "start M<N>", or similar.
---

# Milestone cycle (mini SDD + TDD, autonomous)

Read `CLAUDE.md` and `docs/ROADMAP.md` first. Work on exactly one milestone at a time.

## 1. Pick and branch
- Take the first milestone with status `todo` (or the one the user named). Set it to `doing`.
- `git switch main && git pull && git switch -c milestone/mN-<slug>`.

## 2. Spec (SDD)
- Copy `docs/specs/_TEMPLATE.md` → `docs/specs/mN-<slug>.md` and fill it.
- Acceptance criteria must be small and testable. Aim for 3–10.
- Non-trivial technical choices → short ADR in `docs/adr/NNNN-<title>.md` (context, decision, consequences).
- **Security gate:** if the spec contains an open security/auth decision (see CLAUDE.md "When to STOP"), commit the spec, mark the milestone `blocked (needs maintainer)` in the roadmap, and ask the maintainer with concrete options and a recommendation. Do not implement that part until answered. Non-security parts may proceed.
- Commit: `docs: spec for MN <name>`.

## 3. Implement with TDD
For each acceptance criterion:
1. Write the failing test (Go `_test.go`, Vitest, or Playwright). Run it, see it fail for the right reason.
2. Write the minimum code to pass. Run the tests.
3. Refactor if needed, tests stay green.
4. Commit (`feat:` / `fix:` / `test:`), tick the criterion in the spec.

Integration code: tests use fixtures in `testdata/` served by `httptest`; never the network.

## 4. Verify locally
- Full test suite, linters and production build (use the `Makefile` targets).
- If UI changed: launch the `ui-verifier` agent with the list of screens/flows to check.
- Lightweight budget: if the change could affect it, measure binary size, idle RAM and frontend bundle size.

## 5. Pull request
- `git push -u origin HEAD` then `gh pr create` with:
  - Title: Conventional Commit, e.g. `feat: M1 core dashboard`.
  - Body: summary, link to the spec, acceptance-criteria checklist, how it was verified, budget numbers if relevant, new dependencies with justification.

## 6. Review and merge (you merge)
- Launch the `pr-reviewer` agent with the PR number.
- Also launch `security-reviewer` if the diff touches: auth/sessions, secrets/tokens, outbound requests to user-configured URLs, proxying, file/archive handling, plugin loading, HTML/CSS injection points, Docker/CI permissions.
- Fix every confirmed finding, push, re-review. Max 2 fix loops; if findings remain, stop and report to the maintainer.
- Wait for CI: `gh pr checks --watch`. If red, fix (max 2 attempts, then stop and report).
- Before merging, set the milestone to `done` in `docs/ROADMAP.md` inside the PR (never commit directly to main).
- Merge: `gh pr merge --squash --delete-branch`, then `git switch main && git pull`.

## 7. Close
- Report to the maintainer in Spanish, ≤10 lines: what works now, PR link, anything deferred.
- Continue with the next milestone unless the maintainer asked to pause.
