# M2e — Theme style options & ready-made themes

Design: [ADR 0057](../adr/0057-theme-style-options.md).

## Goal
A theme changes the shape of the interface, not only its colours, and the repository ships ten themes that show it.

## Acceptance criteria
1. `settings.theme.style` accepts `corners`, `cards`, `buttons`, `density`, `font` and `background`, each with the words of ADR 0057; any other key is `unknown_field`, any other value `invalid_format`. Server and interface agree (`web/src/lib/theme/testdata/cases.json`).
2. The config schema is v10; a v9 document loads unchanged.
3. `POST /api/theme/import` accepts `navidockTheme` 1 (without `style`) and 2; a version 1 file with `style`, an unknown version or an unknown word is `invalid_theme`.
4. Each option visibly changes the interface through custom properties in `theme.css`; with no style set, the documentation screenshots of the default theme are byte-identical to before.
5. The theme dialog has a Style block with one select per option, previewed live, translated in `en` and `es`; choosing the default removes the option from the saved theme.
6. `themes/` holds the ready-made themes (ten to start with); a test checks every file as the import does, that it sets a style, a mode and every colour of it, and WCAG AA contrast of its colour pairs.
7. `make screenshots` writes one `theme-<name>.png` per file in `themes/`, and the themes guide lists every theme with its image.

## Out of scope
Free values (radius in pixels, font names), fonts from other sites, per-scheme styles, a theme picker inside the dialog.
