# 0070 — Integration categories

## Context
With 35 built-in integrations the docs overview (a flat table) and the flat docs menu are hard to browse. Homarr groups its integrations by kind of service. The same grouping is wanted later in the **+ Add card** picker (M16c), so the category must have one source.

## Decision
- `integration.Manifest` gets `Category string` (`json:"category,omitempty"`), one of a fixed, ordered list in Go: `media`, `arr`, `downloads`, `network`, `server`, `monitoring`, `home`, `apps`, `info`. The registry rejects any other value.
- Every built-in integration sets it (a test fails otherwise).
- For now it is a **built-ins-only** manifest field, like `private` (ADR 0065): a plugin that declares it gets `unsupported_feature`. Plugins show under "Other" where a category is used. Opening it to plugins later only lifts that check and documents the field.
- The docs overview groups integration tiles by category, in the list's order, and the docs menu uses the same groups; docs tests keep both equal to the code.
- Logos are not part of this decision: no logo files are added until their source and licence are chosen.

## Consequences
- One place decides where an integration is listed, for the docs now and the UI later.
- Adding a category is a code change plus its English title in the docs test (and its `en`/`es` label once the UI shows it).
