import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { startPolling, type VisibilitySource } from './poller.js';

class FakeDoc extends EventTarget implements VisibilitySource {
	visibilityState: DocumentVisibilityState = 'visible';
	set(state: DocumentVisibilityState) {
		this.visibilityState = state;
		this.dispatchEvent(new Event('visibilitychange'));
	}
}

describe('startPolling', () => {
	beforeEach(() => vi.useFakeTimers());
	afterEach(() => vi.useRealTimers());

	it('polls now and every interval while visible', () => {
		const poll = vi.fn();
		const stop = startPolling(poll, { interval: 1000, doc: new FakeDoc(), now: Date.now });
		expect(poll).toHaveBeenCalledTimes(1);
		vi.advanceTimersByTime(3000);
		expect(poll).toHaveBeenCalledTimes(4);
		stop();
		vi.advanceTimersByTime(5000);
		expect(poll).toHaveBeenCalledTimes(4);
	});

	it('skips a poll while the previous one is still running', async () => {
		let finish!: () => void;
		const poll = vi.fn(() => new Promise<void>((r) => (finish = r)));
		startPolling(poll, { interval: 1000, doc: new FakeDoc(), now: Date.now });
		vi.advanceTimersByTime(3000);
		expect(poll).toHaveBeenCalledTimes(1);
		finish();
		await Promise.resolve();
		await Promise.resolve();
		vi.advanceTimersByTime(1000);
		expect(poll).toHaveBeenCalledTimes(2);
	});

	it('does not poll while hidden', () => {
		const doc = new FakeDoc();
		doc.visibilityState = 'hidden';
		const poll = vi.fn();
		startPolling(poll, { interval: 1000, doc, now: Date.now });
		vi.advanceTimersByTime(5000);
		expect(poll).not.toHaveBeenCalled();
		doc.set('visible');
		expect(poll).toHaveBeenCalledTimes(1);
	});

	it('pauses when hidden and catches up only if a poll is due', () => {
		const doc = new FakeDoc();
		const poll = vi.fn();
		startPolling(poll, { interval: 1000, doc, now: Date.now });
		vi.advanceTimersByTime(300);
		doc.set('hidden');
		vi.advanceTimersByTime(300);
		doc.set('visible'); // 600 ms since the last poll: not due yet
		expect(poll).toHaveBeenCalledTimes(1);
		vi.advanceTimersByTime(400);
		expect(poll).toHaveBeenCalledTimes(2);
		doc.set('hidden');
		vi.advanceTimersByTime(5000);
		expect(poll).toHaveBeenCalledTimes(2);
		doc.set('visible'); // long overdue: poll at once
		expect(poll).toHaveBeenCalledTimes(3);
	});
});
