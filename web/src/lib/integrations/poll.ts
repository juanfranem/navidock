import { getValues, type ValueMap } from '#lib/api/integrations.js';
import type { Board } from '#lib/config/types.js';
import { startPolling, type VisibilitySource } from '#lib/status/poller.js';

/** Ids of the board's integration cards: card types the catalog knows. */
export function integrationIds(board: Board, known: (type: string) => boolean): string[] {
	return board.sections
		.flatMap((s) => s.cards)
		.filter((c) => known(c.type))
		.map((c) => c.id);
}

/** Where polled values go; `failed` is set while /api/values itself fails. */
export interface ValuesSink {
	results: ValueMap;
	failed: boolean;
}

/**
 * Polls GET /api/values for `ids` with startPolling (ADR 0016): one request
 * for all of them, ids only, nothing while the tab is hidden. Returns stop.
 */
export function pollValues(
	ids: string[],
	sink: ValuesSink,
	{
		fetcher = fetch,
		...timing
	}: { fetcher?: typeof fetch; interval?: number; doc?: VisibilitySource; now?: () => number } = {}
): () => void {
	return startPolling(
		() =>
			getValues(ids, fetcher).then((results) => {
				sink.failed = results === null;
				if (results) sink.results = { ...sink.results, ...results };
			}),
		timing
	);
}
