import type { VisibilitySource } from '#lib/status/poller.js';

/** How long after a frame settles the live view asks for the next (ADR 0048, ADR 0033 Q8 = A). */
export const LIVE_REFRESH_MS = 2000;

export interface LiveRefresher {
	/** The frame asked for (or the first one) finished loading or failed. */
	settled(): void;
	pause(): void;
	/** Reloads at once, unless a frame is still loading. */
	resume(): void;
	/** Cancels everything; nothing more is asked for. */
	stop(): void;
	readonly paused: boolean;
}

/**
 * The live camera view's clock: `reload` is called LIVE_REFRESH_MS after the
 * previous frame settled, never while one is loading, only while the page is
 * visible and not paused. Hidden → nothing; visible again → reload at once.
 * The first frame is assumed to be loading when it starts.
 */
export function liveRefresher({
	reload,
	doc = document,
	interval = LIVE_REFRESH_MS
}: {
	reload: () => void;
	doc?: VisibilitySource;
	interval?: number;
}): LiveRefresher {
	let timer: ReturnType<typeof setTimeout> | undefined;
	let loading = true;
	let paused = false;
	let stopped = false;

	const idle = () => !stopped && !paused && !loading && doc.visibilityState === 'visible';
	const clear = () => {
		clearTimeout(timer);
		timer = undefined;
	};
	const fire = () => {
		clear();
		if (!idle()) return;
		loading = true;
		reload();
	};
	const onVisibility = () => {
		if (doc.visibilityState === 'visible') fire();
		else clear();
	};
	doc.addEventListener('visibilitychange', onVisibility);

	return {
		settled() {
			loading = false;
			clear();
			if (idle()) timer = setTimeout(fire, interval);
		},
		pause() {
			paused = true;
			clear();
		},
		resume() {
			paused = false;
			fire();
		},
		stop() {
			stopped = true;
			clear();
			doc.removeEventListener('visibilitychange', onVisibility);
		},
		get paused() {
			return paused;
		}
	};
}
