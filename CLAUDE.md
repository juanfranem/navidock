# NaviDock

Self-hosted, lightweight, open-source homelab dashboard (inspired by Heimdall, Homarr, Dashy, Glance).
Everything is configurable from the web control panel. MIT licensed. Repo: github.com/juanfranem/navidock (public).

Product scope and milestone status: [docs/ROADMAP.md](docs/ROADMAP.md) (live work only; finished milestones in `docs/roadmap/done.md`, unplanned ideas are `idea` issues, ADR 0085). Architecture decisions: `docs/adr/`.

## Stack
- **Backend:** Go (single static binary, embeds the built frontend). Prefer the standard library; every new dependency needs a one-line justification in the PR.
- **Frontend:** SvelteKit with `adapter-static`, TypeScript. No heavy UI kits.
- **Distribution:** one Docker image (multi-arch) + plain binary. Must run comfortably on Unraid / a Raspberry Pi.
- **Lightweight budget:** idle RAM < 50 MB, frontend initial JS < 150 kB gzip. Report numbers in milestone PRs that touch them.

## Language
- Code, comments, commits, PRs, issues and docs: **English**.
- UI: i18n from day one, `en` + `es`. No hard-coded user-facing strings.
- Talk to the maintainer in Spanish.

## Working mode: autonomous milestones (mini SDD + TDD)
Use the `milestone` skill (`.claude/skills/milestone/SKILL.md`). **Every session starts with its resume check (step 0)**: answered `needs-maintainer` issues, unfinished milestones and open PRs come before new work. Summary:
1. Next pending milestone (big/🏛 ones are designed first by the `architect` agent) in the roadmap → branch `milestone/mN-<slug>`.
2. Mini spec in `docs/specs/` (template there) with testable acceptance criteria.
3. TDD per criterion: failing test → code → green. Small Conventional Commits.
4. Verify locally (tests, lint, build; `ui-verifier` agent when UI changes).
5. PR → `pr-reviewer` agent (+ `security-reviewer` when the trigger list applies) → fix → CI green → squash-merge yourself.
6. Update the roadmap, report briefly, continue with the next milestone.

**Autopilot:** the skill creates `.claude/autopilot` (git-ignored) and a hook binds it to that session; while it exists a Stop hook keeps that session going from milestone to milestone (other sessions in the checkout are not held). Never end a turn with a question or wait for "ok" outside the STOP list below: choose, record the choice, continue. When everything left is blocked on `needs-maintainer` issues, `scripts/wait-maintainer.sh` waits in the background and wakes the session when one is answered. To pause, tell Claude "pausa" (or delete `.claude/autopilot`).

## When to STOP and ask the maintainer
Only for **security and authentication** decisions: login/sessions, how integration secrets are stored, running or loading third-party plugin code, CORS/proxying to user URLs, loading remote CSS/themes. Ask through a GitHub issue labelled `needs-maintainer` (so it can be answered from the phone), then move on to the next independent milestone instead of waiting.
Also stop if blocked: CI or a review loop still failing after 2 fix attempts, or a requirement is ambiguous in a way that changes public behavior.
Everything else (architecture, dependencies, UI design) you decide; record non-trivial choices as an ADR.

## Testing rules
- Integrations are tested **only with mocks**: recorded/handcrafted JSON fixtures in `testdata/` built from each service's official API docs, served via `httptest`. Never call real services or the network in tests.
- Go: table-driven tests, `go test ./... -race`. Frontend: Vitest for logic, Playwright for key flows.
- No secrets anywhere in the repo. `.env*` files are never read or committed.
- A config schema bump (`config.CurrentVersion`) also bumps `SCHEMA_VERSION` in `web/e2e/helpers.ts`; tests never repeat the number.

## Context and token use
Every step re-sends the whole conversation, so what enters it is paid many times.
- Find with Grep/Glob, then Read only the lines you need (`offset`/`limit`); prefer them over `cat`/`grep`/`find`/`ls` in Bash. Don't re-read a file you just edited.
- Filter long command output to failures; never paste whole logs or diffs. A lot to read goes to an `Explore` agent (`haiku`) that returns a summary.
- Only the session that owns a PR waits for its CI; agents never poll (`sleep`, `gh run watch`, monitors).
- **Write the `rtk` prefix yourself** on commands RTK supports: `rtk git …`, `rtk gh …`, `rtk go …`, `rtk npm …`, `rtk prettier …` (not `npx prettier`), `rtk grep`, `rtk find`, `rtk ls`, `rtk wc`, `rtk read <file>` (instead of `cat`). The RTK PreToolUse hook rewrites a bare command, and in auto mode a rewritten command is sent back unreviewed and must be issued again: one wasted round trip each time (≈1,400 in a few days of sessions). Prefer the Read/Grep/Glob tools, which the hook never touches.

## Conventions
- Conventional Commits (`feat:`, `fix:`, `docs:`, `test:`, `chore:`, `refactor:`).
- Squash-merge PRs; PR title = Conventional Commit.
- The CI job names `Go (test, lint, vuln)` and `Web (lint, check, unit, build, audit)` are required checks of the `main` ruleset: renaming them blocks every merge.
- Keep commands for build/test/lint in a `Makefile` (created in M0) and list them below once they exist.

## Commands
`make help` lists targets. Main ones (Linux/macOS/CI; on Windows without `make`, run the command after the arrow):
- `make test` → `go test -race ./...` (needs cgo; plain `go test ./...` locally on Windows) + `cd web && npm run test:unit`
- `make lint` → `golangci-lint run` (pinned version, installed once into `bin/`, see Makefile) + `cd web && npm run lint && npm run check`
- `make build` → `cd web && npm ci && npm run build`, then `go build -o bin/navidock ./cmd/navidock`
- `make e2e` → build the UI, then `cd web && npm run test:e2e` (Playwright starts the Go binary on 127.0.0.1:4173; set `NAVIDOCK_E2E_PORT` to give each parallel checkout or worktree its own port and data dir, or a run reuses another checkout's server)
- `make screenshots` → build the UI, then `cd web && npm run screenshots` (regenerates `docs/images/` from canned data on its own port, e2e port + 2000; `NAVIDOCK_SHOTS_DIR` writes elsewhere)
- `make vuln`, `make audit`, `make docker`, `make fmt`
- `make docs` → hash-pinned Zensical in `.venv-docs`, then `zensical build --clean --strict` (site in `site/`, published to GitHub Pages by `release.yml`, ADR 0055); `make docs-serve` previews it
- Docs (ADR 0056, `docs/about/documentation.md`, skill `documentation`): `make docs-lint` → `cd web && npm run lint:docs`; `make docs-check` → `cd web && npm run docs:check` (after `make docs`); `make docs-media` → `cd web && npm run demos` (GIFs + tour video, needs `ffmpeg`); `make docs-validate` runs lint, doc tests, build and site check; `make docs-links` checks external links (Docker)
- Releases: `make release-prepare [RELEASE_VERSION=X.Y.Z]` (CHANGELOG section), `make release-tag`, `make dist VERSION=X.Y.Z` (binaries + `SHA256SUMS`); `make lint` also runs `make lint-actions` (actionlint).
- Dev with hot reload: `go run ./cmd/navidock -data ./data` (API :8080; `./data` is gitignored) + `cd web && npm run dev` (UI :5173, proxies `/api`).
- Frontend imports use `#lib/<path>.js` (SvelteKit 3 subpath imports need the extension).

## Agent skills

### Issue tracker

Issues live in GitHub Issues (`gh` CLI). See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix` (separate from `needs-maintainer`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` + `docs/adr/`. See `docs/agents/domain.md`.
