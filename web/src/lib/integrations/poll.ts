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

/** TTLs in seconds of the board's integration cards whose type `ttlOf` knows. */
export function boardTtls(board: Board, ttlOf: (type: string) => number | undefined): number[] {
	return board.sections
		.flatMap((s) => s.cards)
		.map((c) => ttlOf(c.type))
		.filter((t): t is number => t !== undefined);
}

const MIN_INTERVAL_S = 30;
const MAX_INTERVAL_S = 60;

/**
 * How often the board polls /api/values (ADR 0026): every 60 s, or faster
 * — down to 30 s — while it shows a live card whose TTL is under a minute.
 */
export function pollInterval(ttls: number[]): number {
	const valid = ttls.filter((t) => Number.isFinite(t) && t > 0);
	const smallest = Math.min(MAX_INTERVAL_S, ...valid);
	return Math.max(MIN_INTERVAL_S, smallest) * 1000;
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
	// A new board starts without the last board's failure, and answers that
	// arrive after stop() are ignored.
	sink.failed = false;
	let stopped = false;
	const stop = startPolling(
		() =>
			getValues(ids, fetcher).then((results) => {
				if (stopped) return;
				sink.failed = results === null;
				if (results) sink.results = { ...sink.results, ...results };
			}),
		timing
	);
	return () => {
		stopped = true;
		stop();
	};
}
