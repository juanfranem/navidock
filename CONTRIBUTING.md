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
3. Open a PR whose title is a Conventional Commit (`type(scope)!: description`; CI checks it). PRs are squash-merged, so the title becomes the commit on `main` and the changelog line: use `!` for a breaking change.

Build, test and lint commands are listed in the `Makefile` (`make help`).

## Releasing
Versions are SemVer tags `vX.Y.Z` on `main` ([ADR 0051](docs/adr/0051-versioning.md)); the flow is in [ADR 0052](docs/adr/0052-release-automation.md).

1. On a branch `release/vX.Y.Z`: `make release-prepare` adds the next version's section to `CHANGELOG.md` from the commits since the last stable tag (`RELEASE_VERSION=X.Y.Z` forces a version, e.g. the first `1.0.0`). Edit the section if useful (a short "Highlights" paragraph), open a PR titled `chore(release): X.Y.Z`, wait for CI, squash-merge.
2. On an up-to-date, clean `main`: `make release-tag` checks that `HEAD` is `origin/main` and that the changelog has the section, then creates and pushes the annotated tag `vX.Y.Z`.
3. The tag starts `.github/workflows/release.yml`: CI again, six binaries + `SHA256SUMS`, the image `ghcr.io/juanfranem/navidock` (`X.Y.Z`, plus `X.Y`, `X`, `latest` when it is the newest of its line), and the GitHub Release with the changelog section as notes.

A pre-release skips step 1: `make release-tag RELEASE_VERSION=1.1.0-rc.1` (its notes are generated from the commits). To try the pipeline without publishing anything: `gh workflow run release.yml --ref main -f version=0.0.0-dryrun.1 -f dry-run=true`. If a release fails after the tag was pushed, fix the cause and re-run the failed jobs, or dispatch it on the tag: `gh workflow run release.yml --ref vX.Y.Z -f version=X.Y.Z -f dry-run=false`.

`go run ./cmd/release next` prints the version the next release would get; `navidock -version` prints a binary's version (`dev-<sha>` for builds that are not a release).

## Security
Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).
