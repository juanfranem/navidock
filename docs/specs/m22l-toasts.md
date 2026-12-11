# M22l — Toasts

## Goal
The app says what happened: a short message appears when a save works, when a request fails and when a card action could not be done, instead of silent success or an error tucked inside a dialog.

## Scope
- In: the toast store and its view; messages for a successful save, a failed request, the settings sections that save at once, and card action errors; `en` + `es`.
- Out (explicitly deferred): undo from a toast; a history of messages; the validation list of a failed save, which stays next to the Save button because it must be read and kept.

## Acceptance criteria
- [x] AC1: `toasts.push({ kind, text })` adds a message; at most three are shown and a fourth removes the oldest; an identical message already on screen is not added twice (unit test with fake timers).
- [x] AC2: an `ok` message leaves after 4 s and an `error` after 8 s; the timer pauses while the pointer or the focus is on the message; every message has a close button with a translated name.
- [x] AC3: messages are rendered in one region at the bottom of the page: `ok` in a `role="status"` region and `error` in a `role="alert"` region, so they are read aloud without moving focus.
- [x] AC4: a successful Save, from edit mode or from the settings page, shows "Saved".
- [x] AC5: a save that fails because the server cannot be reached or answers with an error other than validation or conflict shows an error toast with the translated reason; validation problems and the conflict dialog stay as they are and show no toast.
- [x] AC6: Users and login and Plugins show a toast for each change they store at once, and an error toast when one fails.
- [x] AC7: a card action that fails (for example a connection action button) shows an error toast with the existing message instead of failing silently.
- [x] AC8: toasts enter and leave with the motion tokens, appear at once with reduced motion, never cover the Save bar, and the view-mode cost is reported (initial JS under 150 kB gzip).

## Design notes
- `web/src/lib/toast/toasts.svelte.ts` (module state, `push`, `dismiss`, timers) and `Toaster.svelte`, mounted once in `routes/+layout.svelte`. Texts come from the callers, already translated; the store keeps no HTML.
- Enter and leave use Svelte `transition:` as listed in [ADR 0086](../adr/0086-motion.md).
- Callers: `SaveBar.svelte` (AC4, AC5), `LoginPanel`/`UsersPanel`/`PluginsPanel` (AC6), the card action handler (AC7).

## Tests
- Vitest: `toasts.spec.ts` (AC1, AC2).
- Playwright: `settings.e2e.ts` and `edit.e2e.ts` (AC4), a mocked 500 on save (AC5), `auth.e2e.ts` (AC6), `connection-actions.e2e.ts` (AC7); roles asserted for AC3.
- ui-verifier: one and three stacked toasts in light and dark, desktop and mobile width; a long message; with the Save bar visible; keyboard reach of the close button; a screen-reader pass of both regions.

## Screenshots
None required. Re-record `demo-edit.gif` and `tour.mp4` only if they were not re-recorded after M22k (the "Saved" toast is visible in them).

## Security considerations
Messages are plain text built by the app and rendered as text, never as HTML, so a server or plugin error string cannot inject markup. No request, endpoint or stored value is added. No open decision.

## Risks / open questions
- Too many toasts become noise: only the cases above get one; routine draft edits (Apply in a form) do not.
- Both regions (`status` and `alert`) are always in the DOM, empty until a message arrives: a live region inserted together with its content may not be announced by some screen readers. Cost: an empty `role="alert"` always exists, so page-level `getByRole('alert')` in e2e matches it too; those locators use `alerts(page)` from `e2e/helpers.ts`, which leaves the toast region out.
- A 401 on save keeps only its inline "Sign in to save changes." (a login prompt, not a failure to repeat); only other HTTP errors and an unreachable server (status 0) also toast.
- Failures inside the Add/Update plugin dialogs stay in their dialogs; their successes toast through the panel.
- On an HTTP save failure (and on a key that was not stored) the text appears both inline and as a toast. Accepted: the inline text is where the user looks to fix it, the toast is seen even when the page is scrolled away.
- `ok` and `error` toasts live in two regions (`status` and `alert`), so the on-screen order is by kind (successes above errors), not by arrival.
