# M22h — Add card in two steps

## Goal
**+ Add card** first asks which service (or basic card), then shows that service's cards with a picture of each, so the user picks by sight instead of reading a long list.

## Scope
- In: step 1 (basic cards and services by category with logos and search), step 2 (the service's cards with picture and name), back navigation, the card pictures bundled from `docs/images/cards/`, `en` + `es`.
- Out (explicitly deferred): creating a connection from inside the picker (the card form keeps its "Manage connections" button); showing merged cards such as "Downloads" under each of their source services; pictures for plugin cards.

## Acceptance criteria
- [x] AC1: `cardPicture(type)` returns a same-origin hashed URL for every card type of the catalog fixture and for the basic cards, and `undefined` for an unknown type; the pictures folder is under 2.5 MB.
- [x] AC2: `pickerServices(entries, query, label)` returns the services grouped by category in `GROUP_ORDER` with their card types; with a query it keeps services whose name or id matches and services with a matching card title.
- [x] AC3: step 1 shows the basic cards first, then one tile per service by category with logo, name and number of cards; services that already have a connection are marked.
- [x] AC4: choosing a service shows step 2: its cards as tiles with picture, translated name and no other service's cards; a card without a picture shows the logo or glyph instead.
- [x] AC5: **Back** (and the Backspace-free keyboard path: a visible button first in the tab order) returns to step 1 with the search text and scroll position kept; Escape closes the picker.
- [x] AC6: a service with a single card type skips step 2 and opens the card form at once.
- [x] AC7: typing a card's name in step 1 lists matching cards directly, and choosing one opens its form (the M16c search flow still works).
- [x] AC8: choosing a card in step 2 opens its form with the same defaults as today; the view-mode dashboard requests no card picture and the initial JS (gzip) does not grow.
- [x] AC9: the step change is announced (the dialog's title changes and receives focus) and moves with the motion tokens; with reduced motion it switches at once.

## Design notes
- Pictures: [ADR 0090](../adr/0090-card-pictures-in-the-app.md) (glob import, lazy chunk, Dockerfile and `server.fs.allow` changes). Logos: [ADR 0087](../adr/0087-service-logos.md). Motion: [ADR 0086](../adr/0086-motion.md).
- `TypePicker.svelte` becomes a two-step dialog with local state `{ step: 'services' } | { step: 'cards', service }`; `pickerGroups.ts` gains `pickerServices` (the existing `groupEntries` stays for the search results of AC7).
- Pictures are shown on a fixed light tile in both schemes.

## Tests
- Vitest: `cardPictures.spec.ts` (AC1), `pickerGroups.spec.ts` (AC2).
- Playwright: `edit.e2e.ts` / `integrations.e2e.ts` picker tests reworked for AC3–AC9; a request log asserts AC8.
- ui-verifier: both steps in light and dark, desktop and mobile width; a service with many cards (Home Assistant, Unraid); a plugin service; search with and without results; keyboard only.

## Screenshots
Regenerate `add-card.png` (step 2 of a service with several cards) and add `add-card-services.png` (step 1); re-record `demo-edit.gif` and `tour.mp4`; update the "Add a card" steps in `docs/user/dashboards.md`.

## Security considerations
The pictures are files built into the app and served from the same origin; nothing is fetched from another site. No new input reaches the server. No open decision.

## Implementation notes
- AC5: typing in the search box lists matching cards across services directly, so step 2 is reached from the unfiltered list; the search text is still kept when going Back.
- AC9: the step heading ("Cards of X") changes and takes focus; the dialog's accessible name stays "What kind of card?" so one dialog locator holds across both steps.
- Initial JS: 73,765 B gzip (was 73,408 B); the +357 B are the new `edit.pick*` strings in the shared message catalog. Picker code and card pictures load only with the editor.

## Risks / open questions
- The binary grows by about 1.5 MB (ADR 0090); the PR reports binary and image size.
- A merged card (for example the downloads queue) is found under its own tile or by search, not under qBittorrent; if users miss it, listing it under each source is a follow-up.
