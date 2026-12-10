---
name: milestone
description: Run the next NaviDock milestone end to end, autonomously - spec, TDD implementation, verification, PR, agent review, self-merge. Use when the user says "next milestone", "continue the roadmap", "start M<N>", or similar.
model: opus
---

# Milestone cycle (mini SDD + TDD, autonomous)

Read `CLAUDE.md` and `docs/ROADMAP.md` first. Work on exactly one milestone at a time.

**Models:** each step below names the model to ask for when it hands work to an agent (the Agent tool's `model`). The rule and the full table are in `docs/agents/models.md`; change them there first.

## Autopilot (how this skill runs)
- On start, create an empty flag file: `: > .claude/autopilot` (git-ignored). A hook writes this session's id into it right after that command, so the Stop hook (`scripts/autopilot-stop-hook.sh`) blocks ending the turn and sends you back here only in this session; other sessions in the same checkout are left alone.
- **Never end a turn between steps or between milestones.** After a merge, go straight to the next milestone in the same turn. Progress messages are one line, not a report.
- **Never ask the maintainer in chat**, and never end a message with a question ("¿Sigo?", "¿Cierro las PRs?", "¿A o B?"). Outside the CLAUDE.md STOP list, pick your recommended option, do it, and record non-trivial choices in the spec/ADR or PR body. The only channel for questions is a `needs-maintainer` issue.
- Do not use `AskUserQuestion`, do not wait for "ok" to commit, push, open/merge PRs or start the next milestone: the maintainer already authorised the whole cycle.
- **Housekeeping you decide alone:** Dependabot PRs (merge when CI is green and the bump is patch/minor; close an incompatible major with a one-line comment and add an `ignore` rule if it would come back), flaky tests, lint/format fixes, small follow-up `fix:` PRs, roadmap edits, splitting a milestone.
- Long sessions are fine: context is compacted automatically (at ~200k tokens, `autoCompactWindow` in `.claude/settings.json`). Keep state in the repo/GitHub (spec checkboxes, roadmap, PRs) so a compacted or new session resumes from step 0.
- Keep this session's context small: it is re-read on every step. Leave long reads (diffs, logs, many files) to agents and keep only their summaries.
- **Wait by notification, never by polling.** No `sleep`, `until`, `for … sleep` loops, no checking an agent's branch or output file over and over: in past sessions these loops took half of the wall-clock time. Agents run in the foreground unless you have other work to do meanwhile. To wait for CI, run `gh pr checks <n> --watch --fail-fast` (or `gh run watch <id> --exit-status`) with Bash `run_in_background: true`. When the only thing left is waiting for background work (a background agent, a background CI watch), run `touch .claude/autopilot.idle` and end the turn: the Stop hook lets you, and the notification wakes you. **First action after waking: `rm -f .claude/autopilot.idle`.** The hook ignores a flag older than 60 minutes.

## Stopping the autopilot
Stop only in these cases, then report in Spanish (≤10 lines):
1. **Everything left is blocked on the maintainer** (each remaining `todo` milestone is `blocked` or depends on one): start `scripts/wait-maintainer.sh <issue> [<issue>...]` with Bash `run_in_background: true`, say in one line which issues you wait on, and end the turn. When the script exits you are woken up: run step 0. If it timed out (24 h), end the turn without restarting it.
2. **The maintainer asked to pause**, or a CLAUDE.md STOP case that is not a `needs-maintainer` question (e.g. 2 failed fix attempts reported in an issue and nothing independent left): `rm -f .claude/autopilot`, report, end the turn.
3. **Roadmap finished**: `rm -f .claude/autopilot`, report.

## 0. Resume check (always first)
State lives in GitHub and the repo, never only in the conversation. Before picking anything new:
1. `rm -f .claude/autopilot.idle; git fetch && git status`; list open PRs: `gh pr list --author @me`. (A lot to read, such as long logs or many issue threads: an `Explore` agent with `model: haiku` reads and summarises.)
2. **Answered questions:** `gh issue list --label needs-maintainer --state open`. For each, read the comments (`gh issue view <n> --comments`). If the maintainer (`juanfranem`) has answered after the last question:
   - Record the decision in the spec/ADR of that milestone, close the issue with a short comment linking where it was recorded, set the milestone from `blocked` back to `doing`, and resume it (it takes priority over new work).
3. **Unfinished milestone** (status `doing`): switch to its branch `milestone/mN-*` and continue from its state:
   - No spec yet → step 2. Spec with unchecked criteria → step 3 at the first unchecked one (run the tests first to confirm where it really is).
   - PR open → step 6 (review/CI state from `gh pr view` and `gh pr checks`). PR merged but its row still in the roadmap → archive it in a small `docs:` PR (archive rule in step 6), then step 7.
4. Only if nothing is pending, go to step 1.

## 1. Pick and branch
- Take the first milestone with status `todo` whose dependencies are listed in `docs/roadmap/done.md` (or the one the user named). Set it to `doing`.
- `git switch main && git pull && git switch -c milestone/mN-<slug>`.
- If the milestone is marked 🏛 in the roadmap, or turns out big (more than ~10 acceptance criteria, several subsystems, a new public contract or data format, or a 🔒 part), launch the `architect` agent first (`opus`; `fable` when the design changes a public contract or data format, or touches several subsystems). It writes the spec, ADRs and, if needed, splits the milestone into sub-milestones (`M4a`, `M4b`…) in the roadmap. Review its output, then continue at step 3 with the first sub-milestone.

## 2. Spec (SDD)
- Copy `docs/specs/_TEMPLATE.md` → `docs/specs/mN-<slug>.md` and fill it.
- Acceptance criteria must be small and testable. Aim for 3–10.
- Non-trivial technical choices → short ADR in `docs/adr/NNNN-<title>.md` (context, decision, consequences).
- **Security gate:** if the spec contains an open security/auth decision (see CLAUDE.md "When to STOP"), follow **Blocked on the maintainer** below. Non-security parts of the milestone may proceed first if they don't depend on the answer.
- Commit: `docs: spec for MN <name>`.

## 3. Implement with TDD
Hand the implementation to one `implementer` agent (`sonnet`): give it the spec path and the branch; it follows the loop below and reports in a few lines. It starts with far less context than `general-purpose` and does not push or wait for CI (that stays here). A milestone with more than ~8 criteria: give it half the criteria per run. Run it in the foreground (no `run_in_background`): its report comes back in the same turn and nothing has to be waited for. Check its report against the spec and the test run before going on; do small fixes yourself.

For each acceptance criterion:
1. Write the failing test (Go `_test.go`, Vitest, or Playwright). Run it, see it fail for the right reason.
2. Write the minimum code to pass. Run the tests.
3. Refactor if needed, tests stay green.
4. Commit (`feat:` / `fix:` / `test:`), tick the criterion in the spec.

Integration code: tests use fixtures in `testdata/` served by `httptest`; never the network.

## 4. Verify locally
- The implementer's report already holds the full suite, lint and E2E results: check them, do not run the whole suite again. Rerun only the tests and lint for code you changed after its report, plus the production build if it did not run one.
- If UI changed: launch the `ui-verifier` agent (`sonnet`) with the list of screens/flows to check.
- Lightweight budget: if the change could affect it, measure binary size, idle RAM and frontend bundle size.

## 5. Pull request
- `git push -u origin HEAD` then `gh pr create` with:
  - Title: Conventional Commit, e.g. `feat: M1 core dashboard`.
  - Body: summary, link to the spec, acceptance-criteria checklist, how it was verified, budget numbers if relevant, new dependencies with justification.

## 6. Review and merge (you merge)
- Start the CI watch in the background right after pushing (see Autopilot: wait by notification); CI and review then run at the same time.
- Launch the `pr-reviewer` agent (`opus`) with the PR number. A PR whose diff only touches Markdown/docs (`docs/`, `*.md`, roadmap rows) needs no agent review.
- Launch `security-reviewer` (`fable`) **in the same message** (both in parallel) only if the diff itself touches: auth/sessions, secrets/tokens, outbound requests to user-configured URLs, proxying, file/archive handling, plugin loading, HTML/CSS injection points, Docker/CI permissions. Merely calling existing safe helpers (a new integration card using the shared HTTP client, a UI change) is not a trigger.
- Fix every confirmed finding, push, then re-run only the reviewer that had findings, pointing it at the fix commits. Max 2 fix loops; if findings remain, stop and report to the maintainer.
- CI: if the desktop app offers Auto-fix for the PR (ccd_pr tools: `get_status`, `bind_pr`), enable it so CI failures and review comments wake you up; otherwise rely on the background `gh pr checks --watch`. While it runs you may write the spec of the next milestone (steps 1–2, on its own branch from `main`) if it does not depend on this one; switch back when the notification arrives.
- If CI is red → follow **CI red** below. Merge only when green.
- Before merging, inside the PR (never commit directly to main), archive the milestone (ADR 0085): move its row from `docs/ROADMAP.md` to the end of `docs/roadmap/done.md` as `| MN | <title> | [spec](../specs/<file>) |`; when no row of its epic is left in the roadmap, delete the epic's paragraph too. Leftovers that will not be done now become issues labelled `idea`, not roadmap text.
- Merge: `gh pr merge --squash --delete-branch`, then `git switch main && git pull`.

## 7. Watch main after merge
- Find the CI run on `main` for the merge commit (`gh run list --branch main --limit 1`) and, if it is still running, start `gh run watch <id> --exit-status` with Bash `run_in_background: true`. Do not wait for it: go on with the next milestone.
- When it finishes red → follow **CI red**, on a new branch `fix/ci-<short>`, as a PR; that fix comes before any other work. Never merge another PR while `main` is red or its run has not finished.

## 8. Close
- One line in chat (Spanish): milestone done + PR link. The full summary is the PR body.
- Go back to step 0 **in the same turn**. The full report (what works, PR links, anything deferred) is written only when the autopilot stops.

## CI red (used by steps 6 and 7)
1. **Diagnose before touching code.** Read the failing logs: `gh run view <id> --log-failed` (a long log: an `Explore` agent with `model: haiku` finds and quotes the first error). Find the first real error, not the last line.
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
4. Tell the maintainer in chat in one line with the issue link (no question in chat).
5. **Do not wait.** Go back to step 1 and take the next `todo` milestone that does not depend on the blocked one. If every remaining milestone depends on it, follow **Stopping the autopilot** case 1 (background wait, then end the turn).
6. When the answer arrives, the resume check (step 0) picks it up and the blocked milestone continues where it was.
7. Ask as rarely as possible: batch every open security decision of a milestone into **one** issue, and include enough options that "A" is a full answer.
