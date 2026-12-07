import type { ValueMap } from '#lib/api/integrations.js';

/**
 * Latest value per integration card id, filled by the board that is on
 * screen; `failed` while GET /api/values itself fails.
 */
export const valuesState = $state<{ results: ValueMap; failed: boolean }>({
	results: {},
	failed: false
});
