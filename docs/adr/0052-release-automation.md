# 0052 — Release automation: in-house changelog tool, release PR, tag-triggered workflow

Status: accepted (M9 design). The CI permissions listed below are a reviewer checklist item (`security-reviewer` trigger "Docker/CI permissions"), not a maintainer question.

## Context
M9 asks for "release automation (changelog + versions from Conventional Commits)". Facts that shape the design:
- Every change reaches `main` as a squash-merged PR whose title is a Conventional Commit ending in `(#N)` (CLAUDE.md), so `git log` on `main` already *is* the changelog input. Dependabot PRs use `chore:`.
- `main` requires the CI check; nothing pushes to it except merged PRs.
- Pushes and tags made with the workflow `GITHUB_TOKEN` do not start other workflows, and PRs opened with it wait for approval before their checks run ([GITHUB_TOKEN docs](https://docs.github.com/en/actions/concepts/security/github_token)). A bot that opens release PRs or pushes tags therefore needs a PAT or a GitHub App: a new long-lived secret.
- CLAUDE.md: standard library first; workflows today use only `actions/*` and `docker/*` actions plus `golangci/golangci-lint-action`, all pinned by SHA, `permissions: contents: read` at the top.

## Options
1. **release-please** ([googleapis/release-please-action](https://github.com/googleapis/release-please-action)): keeps a release PR updated from Conventional Commits, tags on merge, writes `CHANGELOG.md`. Mature, but a third-party action with `contents: write` + `pull-requests: write`, and its PR's CI only runs automatically with a PAT/App token (see above): a new secret to store.
2. **GoReleaser** ([goreleaser/goreleaser-action](https://goreleaser.com/ci/actions/)): builds binaries, images, checksums and release notes from one YAML. Powerful, but a large third-party tool for what is ~6 `go build` lines and one `docker buildx` call we already have; its changelog groups by regex rather than reading Conventional Commit footers, and it does not maintain `CHANGELOG.md` in the repo.
3. **In-house `cmd/release` (standard library) + a release PR made like any other PR + a tag pushed by a person/agent that triggers `release.yml`.** *Chosen.*

## Decision
Option 3.

**Tool** `go run ./cmd/release <command>`; logic in `internal/release` (pure functions, table tests over `git log` text fixtures), git access only in `cmd/release` through `os/exec`:
| Command | Does |
|---|---|
| `next` | prints the next version from the commits since the newest stable `v*` tag reachable from `HEAD` (bump rules of [ADR 0051](0051-versioning.md)); exits 1 with "no releasable changes" when there are none |
| `changelog [-version X.Y.Z] [-date YYYY-MM-DD]` | inserts a section for that version (default `next`, date today UTC) at the top of `CHANGELOG.md`; refuses a version already present |
| `notes <version>` | prints that version's section of `CHANGELOG.md` (release body); for a pre-release with no section, generates it from the commits since the last stable tag |
| `tags <version>` | prints the image tags for that version given the existing tags (ADR 0053) |
| `check-tag <tag>` | validates `vX.Y.Z[-pre]` and, for a stable version, that `CHANGELOG.md` has its section |

Commit parsing: subject `type(scope)!: description (#N)`; `BREAKING CHANGE:` / `BREAKING-CHANGE:` footer anywhere in the body (squash commits keep the PR's commit list in the body). Sections, in order: **Breaking changes**, **Features** (`feat`), **Bug fixes** (`fix`, `revert`), **Performance** (`perf`); other types (`docs`, `test`, `chore`, `refactor`, `ci`, `build`, `style`) and non-conventional subjects are left out. Each line is the description, with a bold `scope:` prefix if any and the PR as a link to `https://github.com/juanfranem/navidock/pull/N`. `CHANGELOG.md` follows the [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) layout (`## [1.2.0] - 2026-12-20`); a person may edit a section (e.g. add a "Highlights" paragraph) in the release PR, and `notes` returns the edited text.

**Flow for a release** (documented in `CONTRIBUTING.md`, run by the agent or the maintainer):
1. On a branch `release/vX.Y.Z`: `make release-prepare` (= `go run ./cmd/release changelog`, or `RELEASE_VERSION=X.Y.Z` to force; `VERSION` is the version embedded in the binary), review/edit `CHANGELOG.md`, PR titled `chore(release): X.Y.Z`, CI, squash-merge.
2. `make release-tag`: checks that `HEAD` is `origin/main`, the tree is clean and `CHANGELOG.md`'s newest section is `X.Y.Z`; creates the annotated tag `vX.Y.Z` and pushes it. (A pre-release such as `v1.0.0-rc.1` skips step 1.)
3. The tag push starts `.github/workflows/release.yml`.

**What runs where:**
| Event | Workflow | Result |
|---|---|---|
| Pull request | `ci.yml` | tests, lint, e2e, image build for every platform without push, PR-title check |
| Push to `main` | `ci.yml` | same, no publishing (no `edge` image; see Consequences) |
| Push of tag `v*` | `release.yml` | CI again (reusable), binaries, image pushed to GHCR, GitHub Release |
| Manual `workflow_dispatch` of `release.yml` with `version` and `dry-run` (default true) | `release.yml` | dry run: builds the dispatched ref with that version, everything except logging in, pushing the image and creating the release (no tag needed); non-dry: re-runs the release of the existing tag `v<version>` |

**`release.yml` jobs and permissions** (top level `permissions: {}`; each job states its own; `concurrency: release-<tag>`, never cancelled):
| Job | Needs | Permissions | Does |
|---|---|---|---|
| `ci` | – | `contents: read` | `uses: ./.github/workflows/ci.yml` (ci.yml gains `on: workflow_call`) |
| `prepare` | – | `contents: read` | checkout with full history; version from the tag or the dispatch input; `check-tag` (dry runs: format only); the tagged commit is an ancestor of `origin/main`; `notes` → artifact; `tags` → job output |
| `binaries` | `ci`, `prepare` | `contents: read` | `make dist VERSION=X.Y.Z` → binaries + `SHA256SUMS` → artifact |
| `image` | `ci`, `prepare` | `contents: read`, `packages: write` | buildx; `docker login ghcr.io` in a shell step with `GITHUB_TOKEN` on stdin; build and push (ADR 0053); dry-run builds without pushing and without logging in |
| `publish` | `binaries`, `image`, `prepare` | `contents: write` | skipped on dry-run; downloads artifacts; `gh release create vX.Y.Z --verify-tag --title "NaviDock X.Y.Z" --notes-file notes.md` with the files; `--prerelease` for a pre-release, `--latest=false` unless `latest` is among the image tags |

Rules for every workflow change (reviewers check them): actions pinned by full commit SHA with the version in a comment; only official `actions/*` and `docker/*` actions (new ones: `actions/upload-artifact`, `actions/download-artifact`); `persist-credentials: false` on every checkout; event values (tag name, PR title, dispatch inputs) reach `run:` scripts only through `env:`, never `${{ }}` inside the script; `packages: write` only in `image`, `contents: write` only in `publish`; no `pull_request_target`, no `workflow_run`. Workflows are linted with `actionlint` (pinned, `go run`, like golangci-lint) in `make lint` and CI.

**PR-title check** (new `ci.yml` job, `pull_request` only, `contents: read`): the title (through `env:`) must match `^(feat|fix|perf|revert|docs|test|chore|refactor|ci|build|style)(\([a-z0-9-]+\))?!?: .+` — the squash commit becomes that title, so the changelog depends on it.

## Consequences
- No new secret, no third-party release action, no bot writes to `main`; the changelog is reviewed in an ordinary PR. Cost: ~400 lines of Go + tests to maintain and two manual commands per release (`make release-prepare`, `make release-tag`).
- A tag on a commit that is not on `main`, a stable tag without a changelog section, or a failing CI stops the release before anything is published. If `publish` fails after `image` pushed, re-running the failed job finishes the release (the image push is idempotent for the same tag).
- **No `edge` image from `main`** for 1.0: fewer published artifacts, no `workflow_run`, no write token on `main` pushes. Adding it later is one job in `release.yml` triggered on `main` with the same permissions as `image`; not needed by anything in the roadmap.
- Only the maintainer starts a release (amendment below).

## Amendment ([#92](https://github.com/juanfranem/navidock/issues/92) = A)
A tag ruleset on `refs/tags/v*` lets only the maintainer (bypass list) create `v*` tags and nobody update or delete them. The agent prepares everything up to the tag (release PR, changelog, checks, dry runs) and asks the maintainer to run `make release-tag` (or `make release-tag RELEASE_VERSION=…-rc.N`); it never pushes a release tag itself. No `release` environment approval (option B was not chosen). Setting up the ruleset (GitHub → Settings → Rules → Rulesets → New tag ruleset: target `v*`, restrict creations, restrict updates, restrict deletions, bypass list = the maintainer) is a maintainer step of M9e.
