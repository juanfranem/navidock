import { describe, expect, it, vi } from 'vitest';
import { getStatus } from './status.js';

describe('getStatus', () => {
	it('asks for the ids and returns the map', async () => {
		const body = { a: { state: 'up', code: 200, latencyMs: 3, checkedAt: 'x' } };
		const fetcher = vi.fn().mockResolvedValue(new Response(JSON.stringify(body)));
		expect(await getStatus(['a', 'b c'], fetcher)).toEqual(body);
		expect(fetcher.mock.calls[0][0]).toBe('/api/status?cards=a,b%20c');
	});

	it('sends nothing for no ids', async () => {
		const fetcher = vi.fn();
		expect(await getStatus([], fetcher)).toEqual({});
		expect(fetcher).not.toHaveBeenCalled();
	});

	it('returns null on errors', async () => {
		expect(
			await getStatus(['a'], vi.fn().mockResolvedValue(new Response('', { status: 500 })))
		).toBeNull();
		expect(await getStatus(['a'], vi.fn().mockRejectedValue(new Error('offline')))).toBeNull();
	});
});
