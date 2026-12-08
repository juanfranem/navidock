# Contributing to NaviDock

Thanks for helping! What is done and what comes next is in the [roadmap](docs/ROADMAP.md); design decisions are recorded as [ADRs](docs/adr/).

## Ground rules
- English for code, comments, commits, PRs and docs. User-facing strings go through i18n (`en` + `es`).
- Keep it lightweight: prefer the Go standard library and small frontend dependencies. Justify every new dependency in the PR.
- Every change comes with tests. Integrations are tested with mocked HTTP fixtures only — never real services.
- Never commit secrets, tokens or `.env` files.
- User-visible changes update the [user guide](docs/user/README.md). Tests fail when a flag, a `NAVIDOCK_*` variable or a built-in card type is not documented, or when a link or anchor in any Markdown file is broken.

## Workflow
1. Open an issue first for anything bigger than a small fix.
2. For a feature, write a short spec from the [spec template](docs/specs/_TEMPLATE.md) with testable acceptance criteria; record non-trivial decisions as an ADR in [docs/adr/](docs/adr/).
3. Branch from `main`, use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`…).
4. Open a PR; CI must be green. PRs are squash-merged, with a Conventional Commit as title.

## Commands
Build, test and lint commands are targets of the `Makefile` (`make help` lists them):

| Command | Does |
|---|---|
| `make test` | Go tests with the race detector, then the web unit tests (Vitest) |
| `make lint` | `golangci-lint`, then ESLint, Prettier and `svelte-check` |
| `make build` | builds the web UI, then `bin/navidock` |
| `make e2e` | builds the UI, then runs the Playwright tests against the real binary |
| `make vuln`, `make audit` | `govulncheck` and `npm audit` |
| `make docker`, `make fmt` | builds the image; formats Go and web code |

Without `make` (Windows): `go test ./...`, `cd web && npm run test:unit`, `cd web && npm run lint && npm run check`, `cd web && npm ci && npm run build`, `go build -o bin/navidock ./cmd/navidock`.

For development with hot reload: `go run ./cmd/navidock -data ./data` (API on :8080) and `cd web && npm run dev` (UI on :5173, proxies `/api`).

## Security
Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).
