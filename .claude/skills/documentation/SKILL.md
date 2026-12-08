---
name: documentation
description: Maintain NaviDock's documentation - README, the docs site in docs/, screenshots, recordings and diagrams - and keep it true to the code. Use when a change is user-visible, when asked to write, update, restructure, audit or review docs, to add a page, or to regenerate docs media.
model: sonnet
---

# Documentation

The documentation skills are shared between coding agents and live in `.agents/skills/` (ADR 0056). This file only makes them discoverable by Claude Code; it holds no procedure of its own, so there is nothing here to keep in sync.

Read `.agents/skills/documentation/SKILL.md` now and follow it. It calls the others when it needs them:

| Skill | File | For |
|---|---|---|
| documentation | `.agents/skills/documentation/SKILL.md` | the whole workflow; start here |
| documentation-audit | `.agents/skills/documentation-audit/SKILL.md` | what the code really does, with evidence |
| visual-documentation | `.agents/skills/visual-documentation/SKILL.md` | screenshots, recordings, diagrams |
| documentation-review | `.agents/skills/documentation-review/SKILL.md` | an independent check before the pull request |
