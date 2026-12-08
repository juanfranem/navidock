import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Board } from '#lib/config/types.js';
import type { VisibilitySource } from '#lib/status/poller.js';
import { boardTtls, integrationIds, pollInterval, pollValues, type ValuesSink } from './poll.js';

class FakeDoc extends EventTarget implements VisibilitySource {
	visibilityState: DocumentVisibilityState = 'visible';
	set(state: DocumentVisibilityState) {
		this.visibilityState = state;
		this.dispatchEvent(new Event('visibilitychange'));
	}
}

const card = (id: string, type: string) => ({ id, type, w: 1, h: 1, options: {} });
const board: Board = {
	id: 'b',
	slug: 'b',
	title: 'B',
	sections: [
		{ id: 's1', title: '', span: 1, cards: [card('l', 'link'), card('n', 'demo.news')] },
		{ id: 's2', title: '', span: 1, cards: [card('g', 'gone.card'), card('w', 'demo.weather')] }
	]
};

const result = { value: null, fetchedAt: null, stale: false, error: { code: 'x', at: 'a' } };
// Lets the fetch promise chain (including reading the body) settle; only
// timers and Date are faked, so setImmediate still runs.
const flush = async () => {
	for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r));
};

describe('integrationIds', () => {
	it('keeps cards whose type the catalog knows', () => {
		expect(integrationIds(board, (t) => t.startsWith('demo.'))).toEqual(['n', 'w']);
	});
});

describe('pollInterval (ADR 0032)', () => {
	it.each([
		[[], 60_000], // no integration cards
		[[600, 1800], 60_000], // news only
		[[60], 60_000],
		[[600, 45], 45_000],
		[[30, 600], 30_000],
		[[15, 900], 15_000], // a Home Assistant card
		[[10], 10_000],
		[[1], 10_000],
		[[0, -5, Number.NaN], 60_000]
	])('ttls %j → %i ms', (ttls, want) => {
		expect(pollInterval(ttls)).toBe(want);
	});
});

describe('boardTtls', () => {
	it('lists the TTL of every card type the catalog knows', () => {
		const ttl: Record<string, number> = { 'demo.news': 600, 'demo.weather': 30 };
		expect(boardTtls(board, (t) => ttl[t])).toEqual([600, 30]);
	});
});

describe('pollValues', () => {
	it('polls at the given interval', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
		try {
			const fetcher = vi.fn(() => Promise.resolve(new Response(JSON.stringify({}))));
			const stop = pollValues(
				['n'],
				{ results: {}, failed: false },
				{
					fetcher,
					doc: new FakeDoc(),
					interval: pollInterval([30]),
					now: Date.now
				}
			);
			await flush();
			vi.advanceTimersByTime(30_000);
			await flush();
			vi.advanceTimersByTime(30_000);
			await flush();
			expect(fetcher).toHaveBeenCalledTimes(3);
			stop();
		} finally {
			vi.useRealTimers();
		}
	});
});

describe('pollValues', () => {
	beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] }));
	afterEach(() => vi.useRealTimers());

	it('asks once for all ids and makes no request while the tab is hidden', async () => {
		const doc = new FakeDoc();
		const fetcher = vi.fn(() => Promise.resolve(new Response(JSON.stringify({ n: result }))));
		const sink: ValuesSink = { results: {}, failed: false };
		const stop = pollValues(['n', 'w'], sink, { fetcher, doc, interval: 1000, now: Date.now });
		await flush();
		expect(fetcher).toHaveBeenCalledTimes(1);
		expect(fetcher.mock.calls[0]).toEqual(['/api/values?cards=n,w', { cache: 'no-store' }]);
		expect(sink.results).toEqual({ n: result });

		doc.set('hidden');
		vi.advanceTimersByTime(5000);
		expect(fetcher).toHaveBeenCalledTimes(1);
		doc.set('visible');
		await flush();
		expect(fetcher).toHaveBeenCalledTimes(2);
		stop();
	});

	it('marks a failed request and clears it on success', async () => {
		const fetcher = vi
			.fn()
			.mockResolvedValueOnce(new Response('', { status: 500 }))
			.mockResolvedValue(new Response(JSON.stringify({ n: result })));
		const sink: ValuesSink = { results: {}, failed: false };
		const stop = pollValues(['n'], sink, {
			fetcher,
			doc: new FakeDoc(),
			interval: 1000,
			now: Date.now
		});
		await flush();
		expect(sink.failed).toBe(true);
		vi.advanceTimersByTime(1000);
		await flush();
		expect(sink.failed).toBe(false);
		expect(sink.results).toEqual({ n: result });
		stop();
	});
});

describe('pollValues on a new board', () => {
	it('clears an old failure and ignores answers after stop', async () => {
		const sink: ValuesSink = { results: {}, failed: true };
		let answer!: (r: Response) => void;
		const fetcher = vi.fn(() => new Promise<Response>((r) => (answer = r)));
		const stop = pollValues(['n'], sink, { fetcher, doc: new FakeDoc(), interval: 1000 });
		expect(sink.failed).toBe(false);
		stop();
		answer(new Response('', { status: 500 }));
		await flush();
		expect(sink.failed).toBe(false);
	});
});
