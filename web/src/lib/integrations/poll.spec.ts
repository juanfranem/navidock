import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Board } from '#lib/config/types.js';
import type { VisibilitySource } from '#lib/status/poller.js';
import { integrationIds, pollValues, type ValuesSink } from './poll.js';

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
