import type { StatusMap } from '#lib/api/status.js';

/** Latest status per card id, filled by the board that is on screen. */
export const statusState = $state<{ results: StatusMap }>({ results: {} });
