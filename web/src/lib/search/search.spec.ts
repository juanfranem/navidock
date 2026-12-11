import { describe, expect, it } from 'vitest';
import type { Card, ConfigDocument } from '#lib/config/types.js';
import { searchIndex, searchRank, type SearchEntry } from './search.js';

const card = (id: string, type: string, options: unknown): Card => ({
	id,
	type,
	w: 1,
	h: 1,
	options
});

const doc: ConfigDocument = {
	version: 18,
	boards: [
		{
			id: 'b1',
			slug: 'home',
			title: 'Home',
			sections: [
				{
					id: 's1',
					title: 'Apps',
					span: 12,
					cards: [
						card('c1', 'link', { label: 'Jellyfin', url: 'https://jf.example/', newTab: true }),
						card('c2', 'link', { label: 'Broken', url: 'javascript:alert(1)' }),
						card('c3', 'note', { text: 'hello' }),
						card('c4', 'bookmarks', {
							title: 'Docs',
							links: [
								{ label: 'Go docs', url: 'https://go.dev/doc' },
								{ label: 'Bad', url: 'ftp://x' }
							]
						})
					]
				}
			]
		},
		{ id: 'b2', slug: 'media', title: 'Médiá', sections: [] }
	]
};

const label = (k: string) => k.toUpperCase();

const entry = (title: string): SearchEntry => ({
	kind: 'link',
	kindLabel: 'l',
	title,
	board: 'B',
	target: 'https://a.example/',
	newTab: false
});

describe('searchIndex', () => {
	it('lists boards, link cards and bookmark entries with a link', () => {
		const idx = searchIndex(doc, label);
		expect(idx.map((e) => [e.kind, e.title, e.board, e.target, e.newTab])).toEqual([
			['board', 'Home', 'Home', 'home', false],
			['board', 'Médiá', 'Médiá', 'media', false],
			['link', 'Jellyfin', 'Home', 'https://jf.example/', true],
			['bookmark', 'Go docs', 'Home', 'https://go.dev/doc', false]
		]);
		expect(idx[2].kindLabel).toBe('LINK');
	});

	it('is empty without a document', () => {
		expect(searchIndex(undefined, label)).toEqual([]);
	});

	it('only contains what the (guest) document contains', () => {
		const guest: ConfigDocument = { ...doc, boards: [{ ...doc.boards[0], sections: [] }] };
		expect(searchIndex(guest, label).map((e) => e.title)).toEqual(['Home']);
	});
});

describe('searchRank', () => {
	const idx = searchIndex(doc, label);
	const titles = (q: string) => searchRank(idx, q).map((e) => e.title);

	it('returns the boards for an empty query', () => {
		expect(titles('')).toEqual(['Home', 'Médiá']);
		expect(titles('   ')).toEqual(['Home', 'Médiá']);
	});

	it('ignores case and accents', () => {
		expect(titles('MEDIA')).toEqual(['Médiá']);
		expect(titles('médiá')).toEqual(['Médiá']);
	});

	it('ranks start, then word start, then inside, keeping document order', () => {
		const entries = ['xxgoxx', 'a go b', 'go one', 'go two', 'zzz'].map(entry);
		expect(searchRank(entries, 'go').map((e) => e.title)).toEqual([
			'go one',
			'go two',
			'a go b',
			'xxgoxx'
		]);
	});

	it('returns at most 20 results', () => {
		const many = Array.from({ length: 30 }, (_, i) => entry(`app ${i}`));
		expect(searchRank(many, 'app')).toHaveLength(20);
	});
});
