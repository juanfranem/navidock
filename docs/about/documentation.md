# Maintaining the documentation

How the documentation is written, illustrated and checked, for contributors and coding agents. The decisions behind it are in [ADR 0054](../adr/0054-documentation-layout-and-checks.md) (Markdown checked by tests), [ADR 0055](../adr/0055-documentation-site.md) (this site) and [ADR 0056](../adr/0056-documentation-media-and-checks.md) (media, diagrams and lint).

## Where things live

| Path | What |
|---|---|
| `README.md` | the pitch on GitHub: what NaviDock is, how to try it, links into `docs/` |
| `docs/index.md` | the landing page of the site |
| `docs/user/` | the user guide; every page is listed in `docs/user/README.md` |
| `docs/plugins/` | the plugin author guide, reference and example packages |
| `docs/about/` | architecture, flows, the HTTP API, licences, this page |
| `docs/adr/`, `docs/specs/`, `docs/ROADMAP.md`, `docs/roadmap/` | decisions, specs and the roadmap, for contributors |
| `docs/images/` | screenshots, GIFs and the tour video, all generated |
| `web/screenshots/` | the scripts and invented data that generate `docs/images/` |
| `zensical.toml` | the site's navigation and theme |
| `.agents/skills/` | step-by-step procedures for coding agents that maintain the docs |

## Rules
- The code is the source of truth. Describe what is implemented, not what the roadmap plans, and check a statement against the code or a test before writing it.
- The same Markdown is read on GitHub and on the site. Use plain Markdown, tables, fenced code and Mermaid blocks; avoid syntax only one of the two renders (content tabs, admonitions, GitHub alerts outside `README.md`).
- One place per fact. Link to the page that owns it instead of repeating it.
- A new page goes into the `nav` of `zensical.toml`; a new user page also into `docs/user/README.md`; a new ADR into `docs/adr/README.md`.
- Headings are unique within a page, because links point at them.

## Integration pages
Each built-in integration has a page `docs/user/integrations/<id>.md` that opens the same way (checked by `TestIntegrationPages`), then has the `##` sections Cards, Connect, Key permissions, Options, Refresh and What guests see:

````markdown
# Sonarr

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

What it shows, in one paragraph. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards
...
## Connect

Add a "Sonarr server" in **Connections** with … See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.
````

The category is the integration's `Category` in its manifest, with the title and anchor of its section in `docs/user/integrations.md`. A page whose integration needs no connection says "No connection needed" in Connect and does not link Before you connect. Put in Connect only what is specific to the service; the address, least-rights key, **Connections** and **Test** advice lives once in Before you connect.

## Screenshots, GIFs and the tour video
Every file in `docs/images/` is produced by a script that drives the real interface with invented data. Nothing is edited by hand, and a run fails if the page tries to reach anything but the local server.

| Command | Writes | Needs |
|---|---|---|
| `make screenshots` | the PNG files, from `web/screenshots/shots.ts` | Go, Node |
| `make docs-media` | `demo-*.gif` and `tour.mp4`, from `web/screenshots/demos.ts` and `encode.mjs` | Go, Node, `ffmpeg` on the `PATH` (or its path in `FFMPEG`) |

Without `make`: `cd web && npm run build`, then `npm run screenshots` or `npm run demos`. `NAVIDOCK_SHOTS_DIR=<dir>` writes somewhere else, to compare before replacing.

- The screenshots are repeatable: the same code gives the same bytes, so a changed PNG in a pull request means the interface changed. Recordings differ a little on every run: regenerate them only when what they show has changed.
- To add a screenshot, add a `test('<name>.png', …)` to `shots.ts`, reuse the helpers in `lib.ts`, wait for a state of the page instead of a time, and reference the image from a page with alt text that says what it shows.
- To add a recording, add a test to `demos.ts` and its output to the list in `encode.mjs`. Use a GIF for a loop of a few seconds and MP4 for anything longer.
- Size limits are checked by tests: 400 KB for a PNG, 2000 KB for a GIF, 3000 KB for a video. A file in `docs/images/` that no page references also fails.

## Diagrams
Diagrams are [Mermaid](https://mermaid.js.org/) blocks inside the Markdown, so they are edited as text and drawn by both GitHub and the site in the light and dark themes:

````markdown
```mermaid
flowchart LR
    browser["Browser"] --> navidock["NaviDock"]
```
````

Keep one idea per diagram, quote every label, and use the names the page uses. `make docs-check` fails when a diagram does not draw.

## Checks

| Command | Checks | Runs in CI |
|---|---|---|
| `go test ./internal/docscheck/ ./internal/plugin/ ./cmd/navidock/` | relative links, anchors, alt text, images used and within size, every flag, variable and built-in card documented, the ADR index complete; no network | every pull request (`make test`) |
| `make docs-lint` | Markdown structure with markdownlint (`.markdownlint-cli2.jsonc`) | pull requests that touch the docs |
| `make docs` | the site builds; a broken link stops it | pull requests that touch the docs |
| `make docs-check` | the built site in a browser: the main pages open, images and the video load, diagrams draw in both themes, nothing overflows on a phone | pull requests that touch the docs |
| `make docs-links` | links to other sites, with lychee in Docker (`.lychee.toml`); needs the network | weekly, and by hand; never blocks a pull request |
| `make docs-validate` | the four rows above it: lint, the Go checks, the build, the site check | — |

Without `make`: `cd web && npm run lint:docs`, and after building the site, `cd web && npm run docs:check`.

`make docs-serve` previews the site on `http://127.0.0.1:8000`.

## Publishing
The site is published by the release workflow, from the release's tag, when that release becomes the latest. A merge to `main` publishes nothing, so the site always describes the version people download. To publish a fix between releases: `gh workflow run docs.yml --ref main`, only while `main` has no unreleased user-visible changes.

## For coding agents
The skills in `.agents/skills/` hold the procedures: `documentation` (start here), `documentation-audit` (what the code really does), `visual-documentation` (screenshots, recordings, diagrams) and `documentation-review` (an independent check before a pull request).
