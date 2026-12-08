# 0056 — Documentation media, diagrams and checks

Status: accepted. Builds on [0054](0054-documentation-layout-and-checks.md) (Markdown checked by Go tests) and [0055](0055-documentation-site.md) (Zensical site), which stay as they are.

## Context
The maintainer asked for documentation that looks like a mature project's: a better README, demonstrations in motion, diagrams of the architecture and of the main flows, and checks that keep all of it from rotting. The repository already had Playwright screenshots from invented data (`make screenshots`), offline Go checks for links, anchors, images and coverage, and a strict Zensical build. The constraints of 0054 and 0055 hold: the Markdown stays readable on GitHub, tests never use the network, nothing is added to the product, its image or the required checks, and tools are installed inside the repository.

## Decisions

### Recordings: Playwright's screencast, encoded with ffmpeg
`web/screenshots/demos.ts` drives the real interface on the same demo board and canned answers as the screenshots (shared in `lib.ts`) and records with `page.screencast`, which also draws the pointer and the chapter titles of the tour. `encode.mjs` turns the recordings into `docs/images/demo-*.gif` (short loops, shown in the README, which cannot play video files from the repository) and `docs/images/tour.mp4` (H.264, shown on the site's landing page). `make docs-media` runs both.

- **Remotion** was evaluated and rejected. Its licence is not open source (free for individuals and small companies, paid above that), which does not fit an MIT project any contributor should be able to build; it would add a second React application and a headless-browser renderer to the repository; and what it would add, titles over real footage, Playwright's chapter overlays already give. The tour therefore shows only the real interface.
- **ffmpeg** is a prerequisite of `make docs-media` only, taken from the `PATH` (or `FFMPEG`). The npm packages that download an ffmpeg binary do so in an install script, and this repository installs npm packages with `--ignore-scripts`; they also ship GPL builds. Nothing else needs ffmpeg: CI does not encode.
- **Gifski** would give slightly better GIFs at the cost of a second encoder (AGPL). ffmpeg's two-pass palette is enough for a flat interface, so one tool does both formats.
- **Sharp** was not needed: Playwright writes the PNG files at their final size, and the size limits are checked in Go.
- Recordings are not byte-for-byte repeatable (the screenshots are). They are regenerated only when what they show changes, and they are capped: 2000 KB for a GIF, 3000 KB for the video, checked by `internal/docscheck` together with the existing 400 KB for a PNG.
- CI runs the recording script as a smoke test (like the screenshots) so a renamed button breaks the pull request, not the next person who regenerates the media. It writes only raw recordings to the git-ignored `web/test-results/` and does not encode.

### Diagrams: Mermaid in the Markdown
Diagrams are fenced `mermaid` blocks. GitHub draws them, and so does Zensical once the fence is declared in `zensical.toml`, in the light and dark themes, with no build step and no image files to keep in sync. **D2** has better layout control but needs its own binary and exported images, which a GitHub reader would see stale; none of the diagrams needed it.

Content tabs and admonitions are still avoided in `docs/`: GitHub shows them as raw text.

### Checks
| Check | Tool | Where it runs |
|---|---|---|
| Relative links, anchors, alt text, images, coverage | the Go tests of 0054, extended to HTML links, videos and media sizes | every pull request |
| Markdown structure | markdownlint-cli2, a dev dependency of `web/` (the repository's only Node project), configured in `.markdownlint-cli2.jsonc` to the house style | docs pull requests |
| The site builds | `zensical build --strict` (0055) | docs pull requests |
| The site works in a browser: pages, images, video, diagrams in both themes, phone width | Playwright, already installed (`web/docs-site/`) | docs pull requests |
| Links to other sites | lychee, pinned: the action in CI, the Docker image for `make docs-links`; `.lychee.toml` | weekly and by hand |

- External links are not checked on pull requests: another site being down must not block a change. The weekly run opens no issue by itself; its failure shows in the Actions tab.
- **markdownlint-cli2** brings four low-severity `npm audit` findings through its Markdown parser (below the `high` level CI enforces). It only reads this repository's own Markdown. It caught two placeholders written as `<word>` that browsers swallowed as HTML tags.
- **Vale** (prose style) was not adopted: its value is in a tuned vocabulary and style, which is a project of its own; the docs are short enough to review by reading.
- **Mermaid's own command-line checker** would add a second headless browser. Drawing the diagrams in the built site with Playwright checks the same thing where readers see it.
- The docs job stays outside the required checks, as in 0055.

### Agent skills
The procedures for maintaining all this are Agent Skills in `.agents/skills/`, the location shared between coding agents: `documentation` (the entry point, with the writing rules), `documentation-audit`, `visual-documentation` and `documentation-review`. Writing is not a separate skill: it is what the entry point does between the audit and the review. Claude Code reads `.claude/skills/`, so a short `documentation` skill there points at the shared one; the existing skills are untouched.

## Consequences
- `docs/images/` grows by about 5 MB of generated media, and each regeneration of a recording adds its size to the repository's history. That is the reason for the caps and for regenerating only on a visible change.
- Regenerating recordings needs ffmpeg on the contributor's machine; screenshots still need only Go and Node.
- The docs pull-request job now also needs Node and a browser, and takes a few minutes instead of seconds. It runs only for pull requests that touch the docs.
- A new page with a diagram or an image is checked without anyone adding a test for it: the site check finds every diagram and image on the pages it visits, and those pages are the navigation of `zensical.toml`. The video is checked only on the landing page.
