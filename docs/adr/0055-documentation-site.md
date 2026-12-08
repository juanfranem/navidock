# 0055 — Documentation site on GitHub Pages

Status: accepted. Amends [0054](0054-documentation-layout-and-checks.md), which chose Markdown rendered by GitHub and no Pages workflow.

## Context
The maintainer asked for the documentation to be browsable on GitHub Pages, like the docs sites of Homarr, Dashy (Docusaurus) and Homepage (Material for MkDocs): search, navigation, a landing page, and pages that were missing (themes in depth, architecture and stack, licences).

ADR 0054's reasons still hold and constrain the site: the Markdown in `docs/` stays the source and stays readable on GitHub, the offline Go link checks keep working unchanged, and the site must not add a dependency to the product, its image or its CI required checks.

## Options
### Generator
1. **Zensical**, the successor of Material for MkDocs by the same team (Material entered maintenance mode). Reads plain Markdown with relative links, so the files keep working on GitHub; `README.md` becomes a folder's index page. One Python tool, installed only in the docs workflow, with hash-pinned requirements. *Chosen.*
2. Material for MkDocs: same model, but in maintenance mode.
3. VitePress or Docusaurus: a second Node app with its own lockfile and audit, for no gain over 1 for Markdown-only docs.

### When the site is published
1. **On each stable release that becomes `latest`**, from the release tag, plus a manual dispatch. The site then always describes the version people download, and the "docs on `main` may describe unreleased changes" caveat does not reach the site. *Chosen.*
2. On every push to `main`: newest docs, but they describe features users cannot install yet.

## Decision
Generator 1 and publishing 1:

- `zensical.toml` at the repository root; `docs/` is the site. `docs/index.md` is the landing page. `docs/agents/` (instructions for coding agents) is excluded; the ADRs (with an index page that a test keeps complete), the specs they link to, the roadmap and the plugin examples are published, but only the user guide, the plugin guide, architecture, ADR index, roadmap and licences are in the navigation. Links that leave `docs/` (CONTRIBUTING, SECURITY, CHANGELOG, LICENSE) are full GitHub URLs.
- `.github/workflows/docs.yml` builds with `zensical build --strict` (a broken link fails the build) on pull requests that touch the docs; when called by `release.yml` after a release marked `latest`, or dispatched by hand, it also deploys to Pages. Build and deploy are separate jobs: only the deploy job gets `pages: write` and `id-token: write`, and it runs no third-party Python code.
- Zensical and its dependencies are pinned with hashes in `.github/docs/requirements.txt`, generated from `requirements.in` by `uv pip compile --generate-hashes`.
- The `github-pages` environment allows deployments from `main` and from tags `v*` (a release deploys from its tag); creating `v*` tags is limited by the repository's tag rules, so only a release can publish the site.
- `make docs` builds the site locally into `site/` (git-ignored); `make docs-serve` previews it.

## Consequences
- Reverses 0054's "no Pages workflow, no extra CI permission" for one isolated deploy job.
- The docs check is not a required check: a docs-only build failure cannot block a code PR, but the release's docs deploy fails visibly.
- Headings keep GitHub's anchor rules in the Markdown; Zensical builds compatible ids for ordinary headings (duplicate headings differ: avoid them).
- A docs fix between releases reaches the site with the next release. To publish it sooner, dispatch the docs workflow on `main`, but only while `main` has no unreleased user-visible changes.
