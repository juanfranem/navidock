---
name: documentation-audit
description: Build an evidence-based inventory of what NaviDock really implements (routes, flags, variables, config schema, integrations, plugins, login, limits, files on disk) and compare it with the documentation. Use before writing or changing docs, when checking whether a page is still true, or when a code change may have made docs stale. Read-only.
metadata:
  adr: "0054, 0056"
---

# Documentation audit

Read-only: do not edit, build or run the application. The output is a report; someone else writes the docs.

Tests already guarantee the mechanical part, so do not redo it: relative links and anchors resolve, every flag and `NAVIDOCK_*` variable is in `docs/user/configuration.md`, every built-in card type is in `docs/user/integrations.md`, the plugin reference matches the runtime, every ADR is in the index (`internal/docscheck`, `internal/plugin/reference_test.go`, `cmd/navidock/docs_test.go`). The audit is about meaning: is each sentence true, and what is missing.

## Where the truth is

| Topic | Read |
|---|---|
| Flags, variables, start-up checks, logging | `cmd/navidock/main.go`, `cmd/navidock/oidc.go` |
| Routes and who may call them | `internal/server/server.go` (`apiRoutes`), `access.go`, `auth.go`, `plugins.go` |
| Config schema, limits, migrations, saving | `internal/config/` (`validate.go`, `store.go`), `internal/server/config.go` |
| Files in the data directory | `internal/config/store.go`, `internal/auth/store.go`, `internal/plugin/load.go`, `internal/atomicfile/` |
| Login, sessions, throttling, guests, proxy header | `internal/auth/`, `internal/server/auth.go`, `proxy.go`, `config_guest.go`, `values_guest.go` |
| OIDC | `internal/auth/oidc.go`, `internal/auth/links.go`, `internal/server/oidc.go` |
| Card values, cache, deadlines, outbound rules | `internal/integration/fetcher.go`, `registry.go`, `internal/outbound/`, `internal/server/values.go` |
| Status checks | `internal/status/status.go`, `internal/server/status.go` |
| Built-in integrations: cards, refresh times, actions | `internal/integration/builtin/builtin.go`, then each `internal/integration/<service>/` |
| Plugins: install, checks, storage, runtime | `internal/plugin/` (`source.go`, `github.go`, `package.go`, `declarative.go`, `store.go`, `load.go`, `fetch.go`), `internal/server/plugins.go` |
| What the user sees and its exact wording | `web/src/lib/i18n/en.json`, the components in `web/src/lib/`, `web/src/routes/` |
| Polling intervals in the browser | `web/src/lib/integrations/poll.ts`, `web/src/lib/status/poller.ts` |
| Image, platforms, healthcheck, user | `Dockerfile`, `.github/workflows/release.yml`, `Makefile` (`DIST_TARGETS`) |
| Pipelines | `.github/workflows/*.yml` |
| What is a public contract | `docs/adr/0051-versioning.md` |
| Behaviour proven by a test | the `*_test.go` next to the code, `web/e2e/*.e2e.ts` |

`internal/secrets/` may be unreadable under the session's permissions: describe it from its callers and say so.

## Procedure

1. Fix the scope: the packages a change touched (`git diff main...HEAD --stat`), the pages named in the request, or everything.
2. For each topic in scope, read the code first and write down what it does as short facts, each with `path:line`. Copy constants (limits, timeouts, sizes) exactly.
3. Then read the pages that cover the topic (the table in `../documentation/references/writing-guide.md` says which) and sort every statement:
   - **verified**: matches the code (list briefly);
   - **wrong**: contradicts the code (quote the sentence, give the page line and the code line);
   - **unsupported**: no code or test backs it (numbers measured by hand belong here; say where they come from if you can find it);
   - **missing**: implemented and user-visible, mentioned on no page.
4. Look for user-visible features nobody documented: walk the keys of `en.json` and the components under `web/src/lib/`, and check that each feature has a home.
5. Note duplication: the same fact stated on more than one page, with the lines.

## Report format

```text
## <topic>
Facts, in order, each with path:line
Verified: <one line>
Wrong:
- <page:line> says "<quote>"; the code does <fact> (<path:line>)
Unsupported: …
Missing: …
```

End with the five findings most worth fixing, and state what you could not read or verify. Do not propose page rewrites.
