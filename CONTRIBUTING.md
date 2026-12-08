# Contributing to NaviDock

Thanks for helping! What is done and what comes next is in the [roadmap](docs/ROADMAP.md); design decisions are recorded as [ADRs](docs/adr/).

## Ground rules
- English for code, comments, commits, PRs and docs. User-facing strings go through i18n (`en` + `es`).
- Keep it lightweight: prefer the Go standard library and small frontend dependencies. Justify every new dependency in the PR.
- Every change comes with tests. Integrations are tested with mocked HTTP fixtures only — never real services.
- Never commit secrets, tokens or `.env` files.
- User-visible changes update the [user guide](docs/user/README.md); a new page also goes into the `nav` of `zensical.toml`, and a new ADR into the [ADR index](docs/adr/README.md). Tests fail when a flag, a `NAVIDOCK_*` variable or a built-in card type is not documented, or when a link or anchor in any Markdown file is broken. Screenshots, recordings, diagrams and the docs checks are explained in [Maintaining the documentation](docs/about/documentation.md).

## Workflow
1. Open an issue first for anything bigger than a small fix.
2. For a feature, write a short spec from the [spec template](docs/specs/_TEMPLATE.md) with testable acceptance criteria; record non-trivial decisions as an ADR in [docs/adr/](docs/adr/).
3. Branch from `main`, use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`…).
4. Open a PR whose title is a Conventional Commit (`type(scope)!: description`; CI checks it). PRs are squash-merged, so the title becomes the commit on `main` and the changelog line: use `!` for a breaking change.

## Commands
Build, test and lint commands are targets of the `Makefile` (`make help` lists them):

| Command | Does |
|---|---|
| `make test` | Go tests with the race detector, then the web unit tests (Vitest) |
| `make lint` | `golangci-lint`, ESLint, Prettier, `svelte-check` and `actionlint` |
| `make build` | builds the web UI, then `bin/navidock` |
| `make e2e` | builds the UI, then runs the Playwright tests against the real binary |
| `make vuln`, `make audit` | `govulncheck` and `npm audit` |
| `make docker`, `make fmt` | builds the image; formats Go and web code |
| `make docs`, `make docs-serve` | builds the [documentation site](https://juanfranem.github.io/navidock/) into `site/` (fails on broken links); previews it on :8000. Needs Python 3 |
| `make docs-validate` | every docs check: Markdown lint, the Go doc tests, the strict build and the built site in a browser. `make docs-links` checks links to other sites (Docker) |
| `make screenshots`, `make docs-media` | regenerate the screenshots; the GIFs and the tour video (needs `ffmpeg`) of `docs/images/` |
| `make dist`, `make release-prepare`, `make release-tag` | release binaries; changelog section; release tag (see Releasing) |

Without `make` (Windows): `go test ./...`, `cd web && npm run test:unit`, `cd web && npm run lint && npm run check`, `cd web && npm ci && npm run build`, `go build -o bin/navidock ./cmd/navidock`.

For development with hot reload: `go run ./cmd/navidock -data ./data` (API on :8080) and `cd web && npm run dev` (UI on :5173, proxies `/api`).

## Releasing
Versions are SemVer tags `vX.Y.Z` on `main` ([ADR 0051](docs/adr/0051-versioning.md)); the flow is in [ADR 0052](docs/adr/0052-release-automation.md).

1. On a branch `release/vX.Y.Z`: `make release-prepare` adds the next version's section to `CHANGELOG.md` from the commits since the last stable tag (`RELEASE_VERSION=X.Y.Z` forces a version, e.g. the first `1.0.0`). Edit the section if useful (a short "Highlights" paragraph), open a PR titled `chore(release): X.Y.Z`, wait for CI, squash-merge.
2. On an up-to-date, clean `main`: `make release-tag` checks that `HEAD` is `origin/main` and that the changelog has the section, then creates and pushes the annotated tag `vX.Y.Z`.
3. The tag starts `.github/workflows/release.yml`: CI again, six binaries + `SHA256SUMS`, the image `ghcr.io/juanfranem/navidock` (`X.Y.Z`, plus `X.Y`, `X`, `latest` when it is the newest of its line), and the GitHub Release with the changelog section as notes.

A pre-release skips step 1: `make release-tag RELEASE_VERSION=1.1.0-rc.1` (its notes are generated from the commits). To try the pipeline without publishing anything: `gh workflow run release.yml --ref main -f version=0.0.0-dryrun.1 -f dry-run=true`. If a release fails after the tag was pushed, fix the cause and re-run the failed jobs, or dispatch it on the tag: `gh workflow run release.yml --ref vX.Y.Z -f version=X.Y.Z -f dry-run=false`.

The release also publishes the [documentation site](https://juanfranem.github.io/navidock/) when it becomes `latest` ([ADR 0055](docs/adr/0055-documentation-site.md)). One-time setup: Pages uses **GitHub Actions** as its source, and the `github-pages` environment allows deployments from `main` and from tags `v*`. To publish docs fixes between releases: `gh workflow run docs.yml --ref main` (only while `main` has no unreleased user-visible changes).

`go run ./cmd/release next` prints the version the next release would get; `navidock -version` prints a binary's version (`dev-<sha>` for builds that are not a release).

## Security
Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).
