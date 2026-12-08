# M15 — Tooling: a model per skill and agent

## Goal
Every project skill and agent runs on the cheapest model that does its kind of work well, so each later milestone costs less. The rule is written once.

## Scope
- In: a `model` line in the four skills of `.claude/skills/` and the four agents of `.claude/agents/`; the model asked for at each step the `milestone` skill hands out; one table in `docs/agents/models.md`; a test that keeps the table and the files equal.
- Out (explicitly deferred): new skills or agents; the shared documentation skills in `.agents/skills/` (other coding agents read them, a Claude model name does not belong there).

## Acceptance criteria
- [x] AC1: every `.claude/agents/*.md` and `.claude/skills/*/SKILL.md` has a `model` of `fable`, `opus`, `sonnet` or `haiku` (`TestAgentModelsTable`).
- [x] AC2: `docs/agents/models.md` lists every skill and agent with the same model, and nothing that does not exist (`TestAgentModelsTable`).
- [x] AC3: the `milestone` skill names the model at each step it hands to an agent (design, implementation, UI check, review, security review, log reading) and points to the table.

## Design notes
By kind of work: Fable for security review and cross-subsystem or public-contract design; Opus for plans and analysis; Sonnet for implementation; Haiku for reading and summarising. `milestone` itself is Opus (it plans and decides) and hands the TDD loop to a Sonnet agent, which is where most tokens go.

## Security considerations
None: no product code, no CI permission change. The security reviewer keeps the strongest model.

## Risks / open questions
- A Sonnet implementation agent may need a second pass on hard milestones; the skill checks its report against the spec and the tests before the pull request.
