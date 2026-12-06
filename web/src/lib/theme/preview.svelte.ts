import type { Theme } from './tokens.js';

/** The theme being edited in the theme dialog, shown before it is applied. */
export const themePreview = $state<{ theme?: Theme }>({});
