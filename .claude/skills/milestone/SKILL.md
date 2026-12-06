---
name: milestone
description: Run the next NaviDock milestone end to end, autonomously - spec, TDD implementation, verification, PR, agent review, self-merge. Use when the user says "next milestone", "continue the roadmap", "start M<N>", or similar.
---

# Milestone cycle (mini SDD + TDD, autonomous)

Read `CLAUDE.md` and `docs/ROADMAP.md` first. Work on exactly one milestone at a time.

## 0. Resume check (always first)
State lives in GitHub and the repo, never only in the conversation. Before picking anything new:
1. `git fetch && git status`; list open PRs: `gh pr list --author @me`.
2. **Answered questions:** `gh issue list --label needs-maintainer --state open`. For each, read the comments (`gh issue view <n> --comments`). If the maintainer (`juanfranem`) has answered after the last question:
   - Record the decision in the spec/ADR of that milestone, close the issue with a short comment linking where it was recorded, set the milestone from `blocked` back to `doing`, and resume it (it takes priority over new work).
3. **Unfinished milestone** (status `doing`): switch to its branch `milestone/mN-*` and continue from its state:
   - No spec yet → step 2. Spec with unchecked criteria → step 3 at the first unchecked one (run the tests first to confirm where it really is).
   - PR open → step 6 (review/CI state from `gh pr view` and `gh pr checks`). PR merged but roadmap not `done` → step 7.
4. Only if nothing is pending, go to step 1.

## 1. Pick and branch
- Take the first milestone with status `todo` whose dependencies are `done` (or the one the user named). Set it to `doing`.
- `git switch main && git pull && git switch -c milestone/mN-<slug>`.
- If the milestone is marked 🏛 in the roadmap, or turns out big (more than ~10 acceptance criteria, several subsystems, a new public contract or data format, or a 🔒 part), launch the `architect` agent first. It writes the spec, ADRs and, if needed, splits the milestone into sub-milestones (`M4a`, `M4b`…) in the roadmap. Review its output, then continue at step 3 with the first sub-milestone.

## 2. Spec (SDD)
- Copy `docs/specs/_TEMPLATE.md` → `docs/specs/mN-<slug>.md` and fill it.
- Acceptance criteria must be small and testable. Aim for 3–10.
- Non-trivial technical choices → short ADR in `docs/adr/NNNN-<title>.md` (context, decision, consequences).
- **Security gate:** if the spec contains an open security/auth decision (see CLAUDE.md "When to STOP"), follow **Blocked on the maintainer** below. Non-security parts of the milestone may proceed first if they don't depend on the answer.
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
- Wait for CI. If the desktop app offers Auto-fix for the PR (ccd_pr tools: `get_status`, `bind_pr`), enable it so CI failures and review comments wake you up; otherwise use `gh pr checks --watch`. Do not poll in a loop.
- If CI is red → follow **CI red** below. Merge only when green.
- Before merging, set the milestone to `done` in `docs/ROADMAP.md` inside the PR (never commit directly to main).
- Merge: `gh pr merge --squash --delete-branch`, then `git switch main && git pull`.

## 7. Watch main after merge
- Check the CI run on `main` for the merge commit (`gh run list --branch main --limit 1`, then `gh run watch <id>` if still running).
- If it is red → follow **CI red**, on a new branch `fix/ci-<short>`, as a PR. Fixing main comes before starting the next milestone.

## 8. Close
- Report to the maintainer in Spanish, ≤10 lines: what works now, PR link, anything deferred.
- Continue with the next milestone unless the maintainer asked to pause.

## CI red (used by steps 6 and 7)
1. **Diagnose before touching code.** Read the failing logs: `gh run view <id> --log-failed`. Find the first real error, not the last line.
2. **Classify the cause:**
   - *Code bug* → reproduce locally with the same command CI ran, write/adjust a test that fails, fix, push.
   - *Flaky test* (passes on rerun, timing/order dependent) → do not just rerun and merge. Fix the test (remove sleeps, isolate state, fake clocks). Rerunning is only allowed to confirm the diagnosis.
   - *CI/infra* (runner, cache, network to package registry, action version) → fix the workflow if it is ours; if it is an external outage, rerun once with `gh run rerun <id> --failed` and note it in the PR.
3. **Attempts:** max 2 fix attempts per failure. Still red → stop and report to the maintainer with the cause, what was tried, and a proposed next step.
4. **Learn:** if the same kind of failure has happened before (or is likely to recur), add a one-line rule to `CLAUDE.md` (e.g. "tests must not depend on the local timezone") in the same PR.

## Blocked on the maintainer
Used for security/auth decisions and for "still failing after 2 attempts".
1. Push the branch with everything done so far (spec, tests, partial code). Do not merge.
2. Open an issue so the maintainer can answer from the phone:
   `gh issue create --label needs-maintainer --title "MN: <decision needed>"` with a body that stands alone: context in 3–5 lines, the options (A/B/C) with trade-offs, your recommendation, and the branch/spec links. Ask for an answer like "A" or "B with <change>".
3. Roadmap: set the milestone to `blocked (needs maintainer) #<issue>`; commit it on the milestone branch.
4. Tell the maintainer in chat in one line with the issue link.
5. **Do not wait.** Go back to step 1 and take the next `todo` milestone that does not depend on the blocked one. If every remaining milestone depends on it, stop and say so.
6. When the answer arrives, the resume check (step 0) picks it up and the blocked milestone continues where it was.
