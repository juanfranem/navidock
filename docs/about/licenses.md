# Licences

## NaviDock
NaviDock is free and open-source software under the **[MIT licence](https://github.com/juanfranem/navidock/blob/main/LICENSE)**. You may use, copy, modify and redistribute it, also commercially, as long as the copyright notice and the licence text travel with it. It comes without any warranty.

Contributions are published under the same licence (GitHub's terms of service call this "inbound = outbound").

## What ships inside NaviDock
The binary and the Docker image contain NaviDock's own code plus the components below. Their licences are all permissive and compatible with MIT.

### Server (Go modules)

| Module | Used for | Licence |
|---|---|---|
| [Go standard library](https://go.dev/LICENSE) | almost everything | BSD-3-Clause |
| [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) | Argon2id password hashes | BSD-3-Clause |
| [`golang.org/x/oauth2`](https://pkg.go.dev/golang.org/x/oauth2) | single sign-on (OIDC) | BSD-3-Clause |
| [`golang.org/x/sys`](https://pkg.go.dev/golang.org/x/sys) | low-level support for `x/crypto` | BSD-3-Clause |
| [`github.com/coreos/go-oidc`](https://github.com/coreos/go-oidc) | single sign-on (OIDC) | Apache-2.0 |
| [`github.com/go-jose/go-jose`](https://github.com/go-jose/go-jose) | verifying OIDC tokens (used by go-oidc) | Apache-2.0 |

`go version -m navidock` lists the exact modules and versions inside any binary.

### Web interface
The interface is compiled at build time; only the runtime parts of these packages end up in the files the browser loads:

| Package | Licence |
|---|---|
| [Svelte](https://github.com/sveltejs/svelte) | MIT |
| [SvelteKit](https://github.com/sveltejs/kit) | MIT |
| [devalue](https://github.com/sveltejs/devalue), [esm-env](https://github.com/benmccann/esm-env), [clsx](https://github.com/lukeed/clsx) (small helpers used by Svelte and SvelteKit) | MIT |
| The section icons in `web/src/lib/icons/glyphs.ts` (path data copied from [Lucide](https://lucide.dev), not installed as a package) | Lucide icons, Copyright (c) Lucide Contributors; parts derived from [Feather](https://feathericons.com), Copyright (c) Cole Bemis; ISC licence, [lucide.dev/license](https://lucide.dev/license) |

The other packages in `web/package.json` (TypeScript, Vite, ESLint, Prettier, Vitest, Playwright…) are build and test tools: they are not distributed.

### Service logos
The logos of the services NaviDock integrates with (in the add-card list, the connections list and edit mode) are files from [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons), copied into the repository and the binary, not installed as a package.

| Set | Copyright | Licence | Commit | Changes |
|---|---|---|---|---|
| [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons) | Copyright (c) 2024 Bjorn Lammers, Meier Lukas, Thomas Camlong and Homarr Labs | [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0) | `a3b1928ca23eb004d33577c7473474aeb0d58bef` | none: the files are unmodified, only renamed |

The licence text is in the repository (`web/src/lib/logos/LICENSE`) and the running app serves it at `/licenses/dashboard-icons.txt`. `web/src/lib/logos/SOURCE.md` lists each file with its upstream name.

### Docker image
The image is built on Google's [distroless `static-debian12`](https://github.com/GoogleContainerTools/distroless) base (Apache-2.0), which carries a few Debian files (CA certificates, time zone data, `/etc/passwd`) under their own licences, listed inside the image under `/usr/share/doc`.

## Trademarks and services
NaviDock is not affiliated with or endorsed by the services it integrates with (Jellyfin, Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Home Assistant, Frigate, Unraid, YouTube, AEMET…). Their names, and the logos shown next to them, are used only to say what a card or connection talks to. A logo stays the trademark of its owner whatever the licence of the drawing, and does not imply endorsement. Icons you add to cards come from wherever you link them and keep their own licences.

## Plugins and themes
Plugins and themes are published by their authors, under the licences they choose; installing one does not change NaviDock's licence. Plugin authors: add a licence file to your plugin's repository so people know what they may do with it. See [Writing a plugin](../plugins/README.md).

## This site
The documentation is part of the repository and under the same MIT licence. It is built with [Zensical](https://zensical.org/) (MIT).
