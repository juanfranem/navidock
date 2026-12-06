# 0002 — In-house i18n instead of a library

## Context
The UI must be translated (`en`, `es`) from day one, with a frontend budget of < 150 kB gzip initial JS. Libraries such as `svelte-i18n` (pulls in `intl-messageformat`) or `typesafe-i18n` add weight or a code generator for features we do not need yet (ICU plurals, lazy loading).

## Decision
A small module in `web/src/lib/i18n`: one JSON dictionary per locale (`en.json` is the source of truth), a Svelte store for the current locale, and a derived `t(key, params)` function with `{name}` interpolation. Locale comes from `navigator.languages`, falling back to `en` (a saved user preference arrives with the settings UI). Missing keys fall back to `en`, then to the key itself. A Vitest test enforces that every locale has exactly the keys of `en`.

## Consequences
- Zero dependencies, < 1 kB of code.
- No pluralisation rules; if we need them later we can use the built-in `Intl.PluralRules` or switch to a library behind the same `t()` API.
