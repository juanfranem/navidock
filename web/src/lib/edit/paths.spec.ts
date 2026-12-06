import { describe, expect, it } from 'vitest';
import { locate } from './paths.js';
import type { ConfigDocument } from '#lib/config/types.js';

const doc: ConfigDocument = {
	version: 1,
	boards: [
		{
			id: 'b1',
			slug: 'home',
			title: 'Home',
			sections: [
				{
					id: 's1',
					title: '',
					span: 1,
					cards: [{ id: 'c1', type: 'link', w: 1, h: 1, options: { label: 'Jelly', url: '' } }]
				}
			]
		}
	]
};

describe('locate', () => {
	it.each([
		[
			'boards[0].sections[0].cards[0].options.url',
			{
				board: 'b1',
				section: 's1',
				card: 'c1',
				where: ['Home', '(untitled)', 'Jelly'],
				field: 'options.url'
			}
		],
		['boards[0].slug', { board: 'b1', where: ['Home'], field: 'slug' }],
		[
			'boards[0].sections[0].span',
			{ board: 'b1', section: 's1', where: ['Home', '(untitled)'], field: 'span' }
		],
		['boards[3].title', { where: [], field: 'boards[3].title' }],
		['version', { where: [], field: 'version' }],
		['', { where: [], field: '' }]
	])('%s', (path, want) => {
		expect(locate(doc, path, '(untitled)')).toEqual(want);
	});
});
