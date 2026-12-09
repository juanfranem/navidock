# Models

Which model each project skill, agent and delegated step runs on. The rule is written here once; the `model` line of each file in `.claude/skills/` and `.claude/agents/` repeats only the name, and `internal/docscheck` fails when the two differ.

## The rule: by kind of work

| Model | Kind of work |
|-------|--------------|
| Fable | Only work that needs deep reasoning: security review, a design that touches several subsystems or a public contract. |
| Opus | Plans and analysis: specs, ADRs, splitting a milestone, pull request review. |
| Sonnet | Implementation: TDD loops, a new integration, docs pages, UI checks in the browser. |
| Haiku | Reading and summarising files, searches, log and test-output summaries. |

When a piece of work fits two rows, take the cheaper one and move up only if it fails.

## Skills and agents

| Name | Kind | Model | Why |
|------|------|-------|-----|
| `milestone` | skill | `opus` | It plans: picks the milestone, writes the spec, reads reviews, decides. It hands the rest out (table below). |
| `new-integration` | skill | `sonnet` | Implementation from a recipe. |
| `documentation` | skill | `sonnet` | Docs pages and media. |
| `playwright-cli` | skill | `sonnet` | Driving a browser. |
| `architect` | agent | `opus` | Specs, ADRs and splitting a milestone. |
| `implementer` | agent | `sonnet` | TDD implementation of one spec. |
| `pr-reviewer` | agent | `opus` | Pull request review. |
| `security-reviewer` | agent | `fable` | Security review. |
| `ui-verifier` | agent | `sonnet` | UI checks in the browser. |

## Steps the `milestone` skill hands out

The Agent tool takes a `model` for one call; it wins over the agent's own setting.

| Step | Who | Model |
|------|-----|-------|
| 0. Resume check, reading logs and test output | `Explore` agent, only when there is a lot to read | `haiku` |
| 1. Design of a 🏛 milestone | `architect` | `opus`; `fable` when it changes a public contract or data format, or touches several subsystems |
| 2. Mini spec and ADRs | the skill itself | `opus` |
| 3. TDD implementation | `implementer` agent, one per milestone, given the spec | `sonnet` |
| 4. UI check | `ui-verifier` | `sonnet` |
| 6. Review | `pr-reviewer` | `opus` |
| 6. Security review | `security-reviewer` | `fable` |
| CI red: reading the failing log | `Explore` agent | `haiku` |
