# 0007 — M1 security decisions (maintainer answers)

## Context
The M1 design left three security questions to the maintainer (M1a spec, "M1 overview"), plus one raised by the M1a security review. Answers came in issues #8 and #9.

## Decisions
- **S1 — Link status ping (#8): option A, server-side check.** The server only requests URLs already saved in the config, addressed by card id. TLS certificates are verified by default, with a per-card "skip TLS verification" opt-in for self-signed homelab certs (sub-question 1 = yes). Private LAN ranges are allowed; link-local and cloud-metadata addresses (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`) are blocked after DNS resolution (sub-question 2 = yes). Implemented in M1d. Extended by #17 (answer A): Alibaba Cloud metadata `100.100.100.200` (only that address; the rest of CGNAT, used by Tailscale, stays allowed) and NAT64 addresses (`64:ff9b::/96`, `64:ff9b:1::/48` at every RFC 6052 position) whose embedded IPv4 is one of the blocked ones. Known limits: NAT64 prefixes chosen by a network operator outside those two ranges are not checked, and since the prefix length used inside `64:ff9b:1::/48` is unknown, a rare legitimate address there can be refused.
- **S2 — Config write API without auth until M3 (#9): option A.** Open API with cross-origin protection, JSON-only writes, size limits and strict validation; README tells users on shared networks to put NaviDock behind their reverse proxy's auth.
- **S3 — Icons from arbitrary URLs: recommendation accepted** (no objection in #9). The browser loads `http(s)` icon URLs directly; image rules are decided with the CSP in M2.
- **DNS rebinding (#9 addendum): option D1, allowed hosts on by default.** Every request whose `Host` is not `localhost`, an IP literal, or a name listed in `NAVIDOCK_ALLOWED_HOSTS` / `-allowed-hosts` (comma-separated) gets `403` with a message explaining how to allow it.

## Consequences
- M1d is unblocked (still depends on M1c).
- Users who reach NaviDock by a hostname (`navidock.home.lan`, a reverse proxy domain) must list it once; the 403 page says so. Access by IP or `localhost` needs no setup, and the Docker healthcheck (`127.0.0.1`) is unaffected.
- Cross-origin protection and allowed hosts are independent layers: the first blocks other sites' pages, the second blocks other sites that resolve to NaviDock's IP.
