import type { ValueMap } from '#lib/api/integrations.js';

/** Latest value per integration card id, filled by the board that is on screen. */
export const valuesState = $state<{ results: ValueMap }>({ results: {} });
