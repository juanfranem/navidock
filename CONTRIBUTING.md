# Contributing to NaviDock

Thanks for helping! NaviDock is in early development; see the [roadmap](docs/ROADMAP.md).

## Ground rules
- English for code, comments, commits, PRs and docs. User-facing strings go through i18n (`en` + `es`).
- Keep it lightweight: prefer the Go standard library and small frontend dependencies. Justify every new dependency in the PR.
- Every change comes with tests. Integrations are tested with mocked HTTP fixtures only — never real services.
- Never commit secrets, tokens or `.env` files.

## Workflow
1. Open an issue first for anything bigger than a small fix.
2. Branch from `main`, use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`…).
3. Open a PR; CI must be green. PRs are squash-merged.

Build, test and lint commands are listed in the `Makefile` (available from milestone M0).

## Security
Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).
