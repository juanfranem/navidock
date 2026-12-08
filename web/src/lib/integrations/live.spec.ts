import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { VisibilitySource } from '#lib/status/poller.js';
import { LIVE_REFRESH_MS, liveRefresher } from './live.js';
import { cardImageURL } from './views.js';

class FakeDoc extends EventTarget implements VisibilitySource {
	visibilityState: DocumentVisibilityState = 'visible';
	set(state: DocumentVisibilityState) {
		this.visibilityState = state;
		this.dispatchEvent(new Event('visibilitychange'));
	}
}

describe('liveRefresher (ADR 0048)', () => {
	let doc: FakeDoc;
	let reload: ReturnType<typeof vi.fn<() => void>>;
	beforeEach(() => {
		vi.useFakeTimers();
		doc = new FakeDoc();
		reload = vi.fn<() => void>();
	});
	afterEach(() => vi.useRealTimers());

	it('refreshes every 2 s, counted from when the previous frame settled', () => {
		expect(LIVE_REFRESH_MS).toBe(2000);
		const r = liveRefresher({ reload, doc });
		// The first frame is still loading: nothing is asked for.
		vi.advanceTimersByTime(10_000);
		expect(reload).not.toHaveBeenCalled();
		r.settled();
		vi.advanceTimersByTime(1999);
		expect(reload).not.toHaveBeenCalled();
		vi.advanceTimersByTime(1);
		expect(reload).toHaveBeenCalledTimes(1);
		// Never two requests at once: waits for this frame first.
		vi.advanceTimersByTime(10_000);
		expect(reload).toHaveBeenCalledTimes(1);
		r.settled(); // a failed frame settles too
		vi.advanceTimersByTime(2000);
		expect(reload).toHaveBeenCalledTimes(2);
		r.stop();
	});

	it('pauses while the page is hidden and reloads at once when visible', () => {
		const r = liveRefresher({ reload, doc });
		r.settled();
		doc.set('hidden');
		vi.advanceTimersByTime(10_000);
		expect(reload).not.toHaveBeenCalled();
		doc.set('visible');
		expect(reload).toHaveBeenCalledTimes(1);
		// Hidden while a frame loads: no refresh after it settles.
		doc.set('hidden');
		r.settled();
		vi.advanceTimersByTime(10_000);
		expect(reload).toHaveBeenCalledTimes(1);
		doc.set('visible');
		expect(reload).toHaveBeenCalledTimes(2);
		// Becoming visible while a frame loads asks for nothing more.
		doc.set('hidden');
		doc.set('visible');
		expect(reload).toHaveBeenCalledTimes(2);
		r.stop();
	});

	it('Pause stops it and Resume reloads at once', () => {
		const r = liveRefresher({ reload, doc });
		r.settled();
		r.pause();
		expect(r.paused).toBe(true);
		vi.advanceTimersByTime(10_000);
		doc.set('hidden');
		doc.set('visible');
		expect(reload).not.toHaveBeenCalled();
		r.resume();
		expect(r.paused).toBe(false);
		expect(reload).toHaveBeenCalledTimes(1);
		// Resuming while a frame loads waits for it.
		r.pause();
		r.resume();
		expect(reload).toHaveBeenCalledTimes(1);
		r.settled();
		vi.advanceTimersByTime(2000);
		expect(reload).toHaveBeenCalledTimes(2);
		r.stop();
	});

	it('stop() cancels everything', () => {
		const r = liveRefresher({ reload, doc });
		r.settled();
		r.stop();
		vi.advanceTimersByTime(10_000);
		doc.set('hidden');
		doc.set('visible');
		r.resume();
		r.settled();
		vi.advanceTimersByTime(10_000);
		expect(reload).not.toHaveBeenCalled();
	});
});

describe('cardImageURL live', () => {
	it('adds live=1 before the version when asked', () => {
		expect(cardImageURL('c1', 'front_door', 4, true)).toBe(
			'/api/cards/c1/image?target=front_door&live=1&v=4'
		);
		expect(cardImageURL('c1', 'front_door', 4, false)).toBe(
			'/api/cards/c1/image?target=front_door&v=4'
		);
	});
});
