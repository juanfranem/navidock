# M8a — Plugins: package format, versions & validation (server)

Design: [ADR 0021](../adr/0021-external-plugins-architecture.md) (source, package, storage, live catalog, cards of missing plugins), [ADR 0022](../adr/0022-declarative-plugin-runtime.md) (declarative runtime, proposed: depends on Q1). Builds on the integration contract (ADRs 0014–0018). This spec also holds the **open security questions of the whole M8** (below), to be batched into one `needs-maintainer` issue.

M8 sub-milestones (roadmap): **M8a** package format & versions → **M8b** live catalog & cards of missing plugins → **M8c** plugin runtime → **M8d** install, update, rollback & remove from GitHub → **M8e** Plugins dialog (UI). M8a and M8b depend on no answer.

## Goal
The server can parse and fully check a plugin package (`navidock-plugin.json`) and compare plugin versions, so later milestones can install it. Nothing is downloaded or installed yet; users see no change.

## Scope
- In: package `navidock-plugin.json` format 1 (ADR 0021 Decision 2) parsed into `integration.Manifest`; `CardSpec` JSON unmarshalling (`ttlSec`, `w`, `h`); plugin manifest checks (built-in checks + relaxations); semver parsing and precedence; GitHub source parsing and canonical form; a runtime seam (`plugin.Runtime`) that checks the runtime-specific parts, with a fake runtime in tests. New package `internal/plugin` (imports `internal/integration`, never `config`/`server`).
- Out: any network access (M8d), the real runtime (M8c), storage and the catalog swap (M8b/M8d), UI (M8e).

## Acceptance criteria
- [x] AC1 *(independent)*: `plugin.ParseSource(s)` accepts `https://github.com/o/r`, `github.com/o/r`, `o/r`, each with optional trailing `/` or `.git`, and returns the canonical `github.com/o/r`; refuses other hosts, `http://`, extra path segments, query/fragment, user info, owner/repo outside the ADR 0021 patterns, `.`/`..` (`invalid_source`). Table test driven by `internal/plugin/testdata/source-cases.json` (reused by the M8e TS validator).
- [x] AC2 *(independent)*: `plugin.ParseVersion` accepts `MAJOR.MINOR.PATCH[-prerelease]` with an optional leading `v` (tags), refuses leading zeros, build metadata and anything else; `Compare` follows semver 2.0 precedence (incl. `1.0.0-alpha < 1.0.0-alpha.1 < 1.0.0-beta < 1.0.0`). Table test with the examples of semver.org §11.
- [x] AC3 *(independent)*: `CardSpec` unmarshals from the JSON it marshals to (`ttlSec` → `TTL`, `w`, `h`); round-trip test over a fixture manifest; existing `MarshalJSON` output unchanged.
- [x] AC4 *(independent)*: `plugin.Parse(data, expect)` checks the envelope: body ≤ 256 KiB; `format` = 1; unknown top-level keys refused; `manifest.version` equals `expect.Version`; `contract` equals `integration.ContractVersion`; `minHost` (optional, semver) ≤ `expect.HostVersion` unless the host version is not semver (dev build); `runtime` is a key of `expect.Runtimes`, else `unsupported_runtime`. Each failure has its own stable code (`too_large`, `invalid_json`, `unsupported_format`, `version_mismatch`, `unsupported_contract`, `host_too_old`, `unsupported_runtime`). Table test over fixtures in `internal/plugin/testdata/packages/`.
- [x] AC5 *(independent)*: the manifest inside passes every check `NewRegistry` applies to built-ins (shared code, not a copy), except that only `en` labels are mandatory (`es` optional), and `nameKey`/`descriptionKey` must exist in `en` (name ≤ 60, description ≤ 500 characters in every locale; any i18n text ≤ 500); a card `view` the host does not render → `unsupported_view`; an `id` equal to a built-in id → `id_taken`. Problems carry a JSON path (`manifest.cards[0].fields[1]`) and a code. Plugin i18n texts with control or format characters (Unicode Cc/Cf, except the zero-width joiner and non-joiner) → `invalid_text`; locale names outside `^[a-z]{2}(-[A-Z]{2})?$` or key names outside `^[A-Za-z0-9._-]{1,100}$` → `invalid_key` (security review).
- [x] AC6 *(independent)*: `Parse` hands each card's raw `fetch` block and the top-level `permissions` to `expect.Runtimes[runtime].Check(...)`; its problems are returned with their paths; a fake runtime in the test proves the seam (accepts, refuses with a path).
- [x] AC7 *(independent)*: `Parse` returns a `plugin.Package{Source, Version, SHA256, NameKey, DescriptionKey, Runtime, Permissions, Manifest, Fetch map[cardType]json.RawMessage}` where `SHA256` is the hex digest of the exact bytes; parsing the same bytes twice yields equal results.
- [x] AC8 *(independent)*: the built-in registry check for `en`+`es` parity is unchanged (existing `builtin_test.go` and registry tests still pass; a new test shows a plugin-only `en` manifest is refused by `NewRegistry` but accepted by `plugin.Parse`).

## Design notes
- Files: `internal/plugin/source.go`, `version.go`, `package.go`, `runtime.go` (the `Runtime` interface: `Name() string`, `Check(perms json.RawMessage, cards map[string]json.RawMessage, m integration.Manifest) []Problem`, and in M8c `New(pkg Package) (integration.Integration, error)`), `testdata/packages/*.json`.
- `integration.CheckManifest(m, CheckOptions{RequireLocales: []string{"en"}, Views: …})` is extracted from `checkManifest` so built-ins and plugins share it; `NewRegistry` calls it with `en`+`es`.
- `expect` = `plugin.Expect{Source, Version, HostVersion, BuiltinIDs, Runtimes}`.

## Security considerations
- Parsing is pure and bounded (256 KiB, `encoding/json`). Nothing is fetched or executed.
- Strings from a package (labels, names) are shown by the UI as text only (ADR 0017).

## Test strategy
Go table tests over handcrafted fixtures (valid package, each failure class). No network, no runtime code.

## Risks / open questions
- If Q1 = B, the WASM asset is pinned from this JSON (`wasm: {sha256, size}`); that is an additive envelope key decided in M8c.

## Open questions for the maintainer
Security decisions reserved to the maintainer (CLAUDE.md: running or loading third-party plugin code, outbound requests, secrets). Context for all of them: login is optional and off by default, and every signed-in user can edit (ADR 0013, no roles); integration secrets are still undecided (#35, ADR 0019); the CSP is `script-src 'self'` + hashes (ADR 0008/0011); Docker images are linux/amd64 + arm64. Suggested answer line for the issue: `1A 2A 3B 4A 5A 6B 7A 8A 8.1(a)`.

### Q1 — What may a plugin execute?
- **A. Nothing: declarative plugins only.** A plugin is JSON: HTTP request templates and JSON-Pointer mappings onto host views, interpreted by NaviDock's own Go code ([ADR 0022](../adr/0022-declarative-plugin-runtime.md)). No third-party code runs anywhere; no dependency; RAM per plugin ≈ its parsed JSON. Cannot do multi-step logins, request chaining, XML, or computed values.
- **B. Sandboxed WebAssembly** with [wazero](https://wazero.io/) (pure Go, zero dependencies; compiler on amd64/arm64). The plugin exports `fetch(options) → value`; its only capability is a host function that performs HTTP through the host client (with Q5 rules); memory limit (e.g. 16 MiB), 20 s deadline with `WithCloseOnContextDone`, no WASI filesystem, clock or env. Arbitrary logic is possible, but it adds one dependency, a few MB to the binary, several MB of RAM per loaded module, and an engine whose sandbox we must trust and keep patched; plugin authors need a WASM toolchain (TinyGo, Rust).
- **C. Subprocesses** (plugin ships native binaries per OS/arch, talks JSON over stdio). Any language, but no sandbox at all on our side (full access to the container's files, network and data dir including `auth.json`), and per-arch release assets.
- **Recommendation: A.** It covers the "show data from a JSON API" case that external plugins mostly are, runs no foreign code, and B can be added later as a second `runtime` value without changing the package format (ADR 0021).

### Q2 — May a plugin ship code or markup that runs in the browser?
- **A. No.** Plugins render only through host views (`list`, `forecast`, `stat`, plus views M5–M7 add); all values are plain text (ADR 0017). CSP unchanged.
- **B. Plugin web components in a sandboxed `<iframe sandbox="allow-scripts">`** served from a separate origin/port, talking to the page through `postMessage`. Rich custom UI; needs a second listener or origin, a message protocol and CSP `frame-src`; a second origin is awkward behind reverse proxies.
- **C. Plugin JS loaded into NaviDock's own origin** (CSP allows the plugin's script hashes). Simplest for authors, but any plugin can then read the session and act as the signed-in user.
- **Recommendation: A.**

### Q3 — Who may install, update, roll back and remove plugins?
- **A. Anyone with *write* access**, like editing the config. With login off that is anyone who can reach the port.
- **B. Only a signed-in user** (local login, OIDC, or reverse-proxy header auth): the plugin routes refuse with `403 login_required` while nobody is signed in, even when login is off. Matches the stakes of loading third-party content; people without login keep using built-ins.
- **C. A or B, and the feature must also be enabled on the host** (`NAVIDOCK_PLUGINS=on`, off by default). Strongest, but not configurable from the panel.
- In every option the plugin routes are *write* class for all methods (guests never learn which plugins exist), and `-no-plugins` starts without plugins for recovery.
- **Recommendation: B.**

### Q4 — How is a plugin trusted, and how is the download's integrity checked?
- **A. Trust on install, pinned.** Before installing, the panel shows the source repository, owner, version, release date, the hosts it will contact (Q5) and the package SHA-256; the user confirms that exact digest; it is stored and re-checked on every start. When GitHub reports an asset `digest`, it must match. Integrity in transit relies on TLS to GitHub. A compromised repository can publish a malicious *new* version, but nothing changes without the user updating (Q7).
- **B. A + a curated allow-list** of repositories published by the NaviDock project (fetched or built in). Safer for non-technical users, but someone must review and maintain the list, and any other repo is refused.
- **C. A + required signatures** (author's minisign/SSH-signature public key pinned on first install, each package signed). Protects against a hijacked GitHub account if the key is kept offline; extra work for authors and a verification dependency or ~200 lines of crypto code.
- **Recommendation: A.**

### Q5 — Which addresses may a plugin's requests reach?
- **A. Only hosts it declares** (`permissions.hosts`: exact names or `*.domain`), **plus the origin of a `url` field the user typed** in the card (e.g. their Pi-hole's address). Enforced by the host on every request and redirect, on top of the `internal/outbound` rules (link-local and metadata always blocked; "no local after public" as decided for integrations in #35 Q3). The install preview lists the hosts.
- **B. Any address the outbound rules allow** (same as a built-in integration with a user URL). Simplest, but a plugin could quietly send card options to a third party.
- **C. A, public addresses only** for declared hosts (LAN only via the user's `url` field). Stops a plugin from declaring `192.168.1.1`, at the cost of plugins for fixed LAN names (`pihole.local`) needing a URL field.
- **Recommendation: A.**

### Q6 — May plugins use secrets (API keys, tokens)?
- **A. No secrets in M8.** Plugins work only with public or unauthenticated APIs and LAN services without keys.
- **B. Through connections (after M4d), host-injected.** A plugin card may reference a connection (M4d); the plugin declares *where* the secret goes (`header: X-Api-Key` or a query parameter name), and the host inserts it only into requests to that connection's origin (bound as in #35 Q4). Declarative plugins never see the value; error texts never include it.
- **C. B, and the secret may also be sent to the plugin's declared hosts** (for cloud APIs with a user key). Needed for "weather API with my key"; widens where a key can go.
- **Recommendation: B**, implemented once M4d is merged (M8c ships without secrets if M4d is still blocked).

### Q7 — How do updates and rollback work?
- **A. Manual and on demand.** "Check for updates" (one GitHub request per plugin, only when clicked) lists newer compatible versions; updating shows the same preview as install and highlights new hosts; the previous version is kept for one-click rollback. Nothing updates by itself.
- **B. A + a daily background check** that shows an "update available" badge (traffic to GitHub every day, even when nobody uses the dashboard).
- **C. Automatic updates.** Convenient, but a hijacked repository reaches every install without anyone looking.
- **Recommendation: A.**

### Q8 — Which sources may plugins come from?
- **A. GitHub repositories only**, from published releases (fixed hosts `api.github.com`, `github.com`, `*.githubusercontent.com`; https only).
- **B. A + Jellyfin-style index files at any https URL** (one URL listing many plugins and their download URLs). Allows self-hosted Gitea/Forgejo catalogs, but downloads from arbitrary hosts.
- **C. A + the default branch** (no release needed). Easier for authors; no stable versions to pin or roll back to.
- Sub-question 8.1: offer GitHub **pre-releases**? (a) never; (b) only when the user ticks "show pre-releases" in the install dialog.
- **Recommendation: A with 8.1 (a).**

### Which sub-milestones wait for which answers
- **M8a, M8b:** none.
- **M8c — runtime:** Q1 (A → ADR 0022; B → a WASM ADR), Q5, Q6 (only its secret AC), Q2 (A assumed: nothing runs in the browser).
- **M8d — install/update from GitHub:** Q3, Q4, Q7, Q8.
- **M8e — Plugins dialog:** Q2, Q3, Q4 (what the preview shows), Q7.
