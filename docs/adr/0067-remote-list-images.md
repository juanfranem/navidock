# 0067 — Remote https images on list items of chosen built-in card types

Status: accepted (design for M13d1). Security answer: [ADR 0061](0061-m11-m14-security-decisions.md) Q8 = B.

## Context
Q8 = B: news thumbnails are loaded by the browser directly, only while "Load icons from other sites" is on, `https` only; the image host sees the viewer's IP; the server fetches nothing. Today the `list` checker keeps an item's `image` only in two forms (ADR 0047, M7e): the exact YouTube thumbnail `https://i.ytimg.com/vi/<id>/mqdefault.jpg` and a card image reference `card-image:<target>`. The checker is shared by every integration and plugin, and its comment says no integration or plugin can make viewers' browsers load images from another host. News thumbnails come from any feed, so their host is arbitrary.

## Options
1. **Accept any https URL in every list value.** Simplest, but plugins (and every other built-in) would gain the power Q8 granted to news thumbnails only.
2. **Proxy the thumbnails through the image route.** Same origin, but the server would fetch arbitrary feed-chosen URLs: Q8 chose the browser, not the server.
3. **A `remoteImages` flag on the card spec, built-ins only; the list checker accepts an https image URL only for card types with the flag.** *Chosen.*

## Decision
- `integration.CardSpec` gains `RemoteImages bool` (JSON `remoteImages`, omitted when false). Plugins: `builtinsOnly` refuses `cards[i].remoteImages` (`unsupported_feature`). Only `news.feed` sets it (M13d1).
- `CheckValueWith` takes the card spec's flag (signature `CheckValueWith(view string, stat bool, v Value, texts map[string]string, opts CheckOptions)` with `CheckOptions{RemoteImages bool}`, or an equivalent; the fetcher passes it from the spec). For `list` items of such cards, `image` is also kept when `integration.IsRemoteImageURL` accepts it:
  - parses as an absolute URL, scheme `https`, ≤ 2048 bytes, no userinfo, no fragment, no spaces or control characters;
  - host is a DNS name with at least one dot, not an IPv4/IPv6 literal and not `localhost` or `*.localhost`; port empty or `443`.
  - the last labels are not a special-use suffix: `.local`, `.lan`, `.internal`, `.home.arpa`, `.test`, `.invalid`, `.example`, `.localdomain` (case-insensitive, whole labels).
  Remaining limit: a public name that points at a home address cannot be told apart without looking it up, which the server does not do.
  The host rules are hardening on top of Q8 (they keep feed-chosen images from pointing the viewer's browser at LAN devices by address); they do not widen it.
- The YouTube and card-image forms keep working for every card. Without the flag nothing changes.
- UI: `readList(data, known, { remoteImages })` mirrors the rule (TS `isRemoteImageURL`, shared cases in `list-cases.json` with a per-case `remoteImages` flag); `listImage` returns such an image as `remote: true`, so `ListView` renders it only while remote images are allowed, exactly like YouTube thumbnails today: no `<img>` element otherwise, so nothing is requested. `Referrer-Policy: no-referrer` (server-wide) already keeps the dashboard address from the image host. The page CSP is unchanged (`img-src 'self' data:`, plus `http: https:` only while remote images are allowed).

## Consequences
- The server never requests a news image; viewers' browsers do, only with the setting on.
- A future built-in that needs the same (e.g. iCal or a bookmarks favicon) sets the flag and gets a security review; plugins would need a new decision.
- Go and TS checkers and their shared cases grow by one rule.
