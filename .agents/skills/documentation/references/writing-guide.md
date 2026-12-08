# Writing guide

## Which page owns what

| Kind of fact | Page | Reader |
|---|---|---|
| What NaviDock is, how to try it | `README.md` (GitHub), `docs/index.md` (site) | someone deciding whether to install |
| What it looks like | `docs/user/tour.md` | same |
| Installing, tags, platforms, systemd, building | `docs/user/install.md` | self-hoster |
| Every flag and `NAVIDOCK_*` variable | `docs/user/configuration.md` (a test requires each one) | self-hoster |
| Boards, cards, edit mode, status checks, import/export | `docs/user/dashboards.md` | user |
| Colours, theme files, custom CSS | `docs/user/themes.md` | user, theme author |
| Connections, keys, every built-in card | `docs/user/integrations.md` (a test requires each card type) | user |
| Login, guests, proxy sign-in, OIDC, host names | `docs/user/login.md` | self-hoster |
| Installing and trusting plugins | `docs/user/plugins.md` | user |
| Backup, upgrade, recovery, logs | `docs/user/troubleshooting.md` | self-hoster |
| Writing a plugin | `docs/plugins/README.md`, `reference.md` (tests tie it to the runtime), `examples/` | plugin author |
| Parts and stack | `docs/about/architecture.md` | contributor |
| Flows, in diagrams | `docs/about/how-it-works.md` | contributor |
| Routes and what is a public contract | `docs/about/api.md` | contributor, operator |
| Why a decision was taken | a new ADR in `docs/adr/` (never rewrite an accepted one; amend with a new one) | contributor |
| Build, test, release commands | `CONTRIBUTING.md` | contributor |
| How the docs themselves are maintained | `docs/about/documentation.md` | contributor, agent |

The README is a pitch, not a manual: if a section grows past a screen, move the detail to its page and link it.

## Style

- English. British spelling where the docs already use it (colour, licence).
- Plain words, short sentences, present tense, "you" for the reader. Say what the reader does and what happens.
- Start a page with one or two sentences that say what it covers. Long pages get a one-line list of links to their sections.
- Name UI elements exactly as `web/src/lib/i18n/en.json` does, in bold: **Edit → Users & login**.
- Code, flags, variables, files and routes in backticks. Fenced blocks always name a language (`sh`, `yaml`, `json`, `text`, `mermaid`).
- Tables for reference material; numbered lists only for steps done in order.
- Security warnings stay where they are and stay bold: login is off at first; never expose NaviDock without login; the proxy header rules.
- Numbers (memory, sizes, timings) need a source: a constant in the code, or "measured for X.Y" with the release they were measured for. Never round a limit differently from the code.
- No marketing words (fast, powerful, seamless, simple) without a number or a fact behind them.
- Say "stable" for the latest release and "`main`" for unreleased changes; the site describes the release.

## Links

- Relative links between files in the repository (`../user/login.md#guests`); full GitHub URLs only for files outside `docs/` linked from inside `docs/` (CONTRIBUTING, SECURITY, CHANGELOG, LICENSE), because the site cannot reach them.
- Anchors follow GitHub's rules: lower case, spaces to `-`, punctuation dropped. Keep headings unique within a page.
- Raw HTML paths (`<img src>`, `<video>`) are not rewritten by the site: use them only in `README.md` and `docs/index.md`, which sit at the root of what they are rendered in. Everywhere else use Markdown image syntax.
