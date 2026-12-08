# M7e — YouTube: thumbnails

Answer used: **Q1 = B** of the M7 security questions ([M7a spec](m7a-youtube-channels.md#open-security-decisions-m7), #60): thumbnails are loaded by the viewer's browser from `https://i.ytimg.com/vi/<id>/mqdefault.jpg`, the URL is built by the server from a validated video id, and they are shown only while "Load icons from other sites" is on ([ADR 0008](../adr/0008-remote-icons-and-csp.md), [ADR 0011](../adr/0011-custom-css-and-theme-import.md)). Never proxied by the server (option C, rejected). Builds on [ADR 0040](../adr/0040-youtube-channel-feeds.md) (M7a) and the `list` view ([ADR 0017](../adr/0017-integration-values-and-stat-variant.md), [ADR 0024](../adr/0024-media-views.md)).

## Goal
A YouTube card shows a small thumbnail next to each video while remote images are allowed; with the setting off the card looks as in M7a and the browser never contacts `i.ytimg.com`.

## Scope
- In: an optional `image` field on `list` items, checked by the server (`CheckValue`) and by the UI reader (`readList`) with the same rule; the YouTube integration fills it from the video id in each item's watch/Shorts link; `ListView` draws it (16:9, fixed size, lazy, decorative) only while remote images are allowed; shared Go/TS cases in `internal/integration/testdata/list-image-cases.json`.
- Out: images for any other host or integration (news stays text-only, ADR 0019 Q5 = A); images in declarative plugin mappings (`internal/plugin/mapping.go` keeps its list fields, so plugins cannot emit `image`); a new `videos` view; server-side proxy or cache; durations, view counts.

## Acceptance criteria
- [x] AC1: `CheckValue("list", …)` keeps `image` only when it is exactly `https://i.ytimg.com/vi/<id>/mqdefault.jpg` with `<id>` = 11 of `[A-Za-z0-9_-]`; anything else (other host, `http`, other path or file name, query, fragment, user info, port, id of 10 or 12 characters or with other characters, surrounding spaces or newlines) is dropped without dropping the item; a non-string `image` makes the value `invalid_value` in Go, like any other mistyped `list` field, and is dropped by the reader. `readList` (TS) keeps exactly the same values: both run the shared cases file.
- [x] AC2: YouTube `Fetch` sets `image` from the video id of each item's link (`/watch?v=<id>` or `/shorts/<id>` on a YouTube host); the URL is built by the server from the validated id. The value still passes `CheckValue("list", true, …)` unchanged.
- [x] AC3: invalid id → no image: a link with an id of the wrong length or characters, a non-YouTube host, or no id at all gives an item without `image` (the item itself stays).
- [x] AC4: with "Load icons from other sites" **on**, the list shows one `<img>` per item that has an image: `src` = that URL, `alt=""`, `loading="lazy"`, `width`/`height` attributes of 16:9 (96×54), so the row does not move when it loads. Checked in Playwright with `i.ytimg.com` intercepted (`route.fulfill` with a tiny local image); no request leaves the machine.
- [x] AC5: with the setting **off**, the list renders no `<img>` at all and **zero requests to `i.ytimg.com`** happen (Playwright request interception counts them), and the CSP stays the M1e one (no CSP violation reported by the e2e guard).
- [x] AC6: in a narrow card (list narrower than 16rem) the thumbnail is hidden and the text keeps the full width; in a wide card it sits left of the text without overflowing the card (Playwright: bounding boxes).

## Design notes
- **Field, not view.** `list` gains `image?: string` (additive; old servers and old UIs ignore it). A `videos` view would duplicate `list` (title, link, source, time) for one extra field.
- **The check is an exact pattern, not a host allow-list.** `^https://i\.ytimg\.com/vi/[A-Za-z0-9_-]{11}/mqdefault\.jpg$` in Go (`value.go`) and TS (`views.ts`). Reasoning: Q1 = B approved exactly this URL form; Q5 = A (feeds and plugins: no images) stays in force. A generic rule ("any https image") would let any integration or a future plugin field make every viewer's browser contact an arbitrary host, which is a new security decision, not covered by Q1. With the exact pattern, whatever produces a list value, the only image a browser can load is a YouTube thumbnail of a well-formed id. Adding hosts later means editing the pattern and asking again.
- **Where the id comes from.** The item's link (`feed.Item.URL`, already the entry's `alternate` link). `https`/`http` on `youtube.com`, `www.youtube.com` or `m.youtube.com`; `/watch` with `v`, or `/shorts/<id>`. The id must match `^[A-Za-z0-9_-]{11}$`; the image URL is a constant prefix + id + constant suffix. The shared `feed` parser is untouched (no `yt:videoId` reading needed).
- **UI.** `ListView` gets the same "remote images allowed" rule as link icons (dashboard setting, or the edit draft's while editing, and never before the page reloads under the new CSP), moved to one helper `remoteImagesBlocked()` used by both. When blocked, the `{#if}` never creates the `<img>`. Layout: the `ul` is a size container; each `li` with an image is a two-column grid (`96px 1fr`), thumbnail `object-fit: cover`, rounded like other card elements; `@container (max-width: 16rem)` hides the thumbnail (`display: none` — lazy images that are not rendered are not fetched by Chromium, and the setting is on anyway in that case). An image that fails to load is removed (state per URL), leaving text only. The default YouTube card (2 of 8 columns in a span-2 section, about 140–180 px of list) is under 16rem, so it shows text only: thumbnails appear once the card is widened (e.g. 4 columns). A stacked layout (full-width image above each title) was rejected for narrow cards: four rows of 16:9 images would push most videos out of a 4-row card.
- **Size.** `mqdefault.jpg` is 320×180, about 10–15 kB; shown at 96×54 CSS px (sharp up to 3× density).

## Security considerations
- The browser contacts only `i.ytimg.com`, only while the user has allowed remote images; the CSP is unchanged (`img-src … https:` with the setting on, `img-src 'self' data:` with it off, ADR 0008/0011). Each viewer's IP reaches Google when thumbnails load (accepted in Q1 = B).
- The server never fetches images; no new endpoint, no new outbound request.
- User text never becomes the image URL: the id is taken from the feed's link and validated; `CheckValue` and `readList` re-check the full URL, so a buggy integration, a tampered value or a plugin cannot point images elsewhere.
- `alt=""`: decorative (the title is the link text), so screen readers do not read a filename.

## Test strategy
- Go: `value_test.go` runs `testdata/list-image-cases.json`; `youtube/fetch_test.go` checks images from the fixtures and a table of links → id (or none).
- TS: `views.spec.ts` runs the same cases file through `readList`.
- Playwright (`youtube.e2e.ts`): `/api/values` and `https://i.ytimg.com/**` intercepted; setting on/off; narrow vs wide card.

## Risks / open questions
- M5d (parallel) adds `internal/integration/testdata/list-cases.json` and a `level` field to list items; this milestone keeps its list edits additive (one field, one check line, a separate cases file) so the merge is mechanical. The image cases can be folded into `list-cases.json` then.
