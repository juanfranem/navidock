/** What the poller needs from `document` (a fake in tests). */
export interface VisibilitySource {
	readonly visibilityState: DocumentVisibilityState;
	addEventListener(type: 'visibilitychange', fn: () => void): void;
	removeEventListener(type: 'visibilitychange', fn: () => void): void;
}

export const POLL_INTERVAL_MS = 60_000;

/**
 * Calls `poll` now and every `interval` ms, but only while the page is
 * visible: hidden tabs make no requests, and a tab that becomes visible
 * again polls right away if the last poll is older than `interval`.
 * Returns a function that stops polling.
 */
export function startPolling(
	poll: () => void,
	{
		interval = POLL_INTERVAL_MS,
		doc = document,
		now = Date.now
	}: { interval?: number; doc?: VisibilitySource; now?: () => number } = {}
): () => void {
	let timer: ReturnType<typeof setTimeout> | undefined;
	let last = -Infinity;

	const run = () => {
		last = now();
		poll();
		schedule(interval);
	};
	const schedule = (ms: number) => {
		clearTimeout(timer);
		timer = setTimeout(run, ms);
	};
	const onVisibility = () => {
		if (doc.visibilityState !== 'visible') {
			clearTimeout(timer);
			return;
		}
		const due = last + interval - now();
		if (due <= 0) run();
		else schedule(due);
	};

	doc.addEventListener('visibilitychange', onVisibility);
	onVisibility();
	return () => {
		clearTimeout(timer);
		doc.removeEventListener('visibilitychange', onVisibility);
	};
}
