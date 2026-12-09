import { describe, expect, it } from 'vitest';
import { catalogState } from './catalog.svelte.js';

const reply = (status: number, body: unknown) =>
	(() => Promise.resolve(new Response(JSON.stringify(body), { status }))) as typeof fetch;

const manifest = {
	id: 'demo',
	version: '1',
	contract: 1,
	cards: [
		{
			type: 'demo.news',
			labelKey: 'n',
			view: 'list',
			stat: false,
			ttlSec: 600,
			w: 1,
			h: 1,
			fields: []
		}
	],
	i18n: { en: { n: 'News' } }
};

describe('catalogState', () => {
	it('polls cards of missing plugins only once the catalog has loaded', async () => {
		expect(catalogState.loaded).toBe(false);
		expect(catalogState.polls('rss.feed')).toBe(false);
		expect(catalogState.missing('rss.feed')).toBe(false);

		await catalogState.load(reply(500, {}));
		expect(catalogState.loaded).toBe(false);
		expect(catalogState.missing('rss.feed')).toBe(false);

		await catalogState.load(reply(200, { contract: 1, integrations: [manifest] }));
		expect(catalogState.loaded).toBe(true);
		expect(catalogState.polls('demo.news')).toBe(true);
		expect(catalogState.polls('rss.feed')).toBe(true);
		expect(catalogState.polls('gone')).toBe(false);
		expect(catalogState.polls('link')).toBe(false);
		expect(catalogState.missing('rss.feed')).toBe(true);
		expect(catalogState.missing('gone')).toBe(true);
		expect(catalogState.missing('demo.news')).toBe(false);
		expect(catalogState.missing('link')).toBe(false);
		// Host card types (ADR 0058) are never missing and never polled.
		for (const type of ['clock', 'note', 'bookmarks', 'search']) {
			expect(catalogState.missing(type)).toBe(false);
			expect(catalogState.polls(type)).toBe(false);
		}
	});
});
