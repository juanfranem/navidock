// The state a card's status dot shows (M22i). The one place that decides it.
import type { ValueResult } from '#lib/api/integrations.js';

export type CardStatus = 'ok' | 'stale' | 'error' | 'loading';

export interface StatusInput {
	/** The card's latest result from the board's poll, if one arrived. */
	result?: ValueResult;
	/** No result because /api/values itself fails. */
	unreachable?: boolean;
	/** A value the card's view cannot read. */
	invalid?: boolean;
}

/**
 * ok: a fresh value. stale: a value that is old or sits under an error.
 * error: no value to show (or one that cannot be read). loading: nothing yet.
 */
export function statusOf({ result, unreachable, invalid }: StatusInput): CardStatus {
	if (!result) return unreachable ? 'error' : 'loading';
	if (invalid) return 'error';
	if (result.error) return result.value ? 'stale' : 'error';
	return result.stale ? 'stale' : 'ok';
}
