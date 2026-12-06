import { describe, expect, it } from 'vitest';
import { moveCard, moveSection, type CardPos } from './moves.js';
import type { ConfigDocument } from './types.js';

function doc(): ConfigDocument {
	const card = (id: string) => ({ id, type: 'link', w: 1, h: 1, options: {} });
	return {
		version: 1,
		boards: [
			{
				id: 'b1',
				slug: 'home',
				title: 'Home',
				sections: [
					{ id: 's1', title: 'A', span: 1, cards: ['a', 'b', 'c'].map(card) },
					{ id: 's2', title: 'B', span: 1, cards: ['d'].map(card) },
					{ id: 's3', title: 'C', span: 1, cards: [] }
				]
			}
		]
	};
}

const ids = (d: ConfigDocument) =>
	d.boards[0].sections.map((s) => s.id + ':' + s.cards.map((c) => c.id).join(''));

describe('moveCard', () => {
	const cases: [string, CardPos, CardPos, string[]][] = [
		[
			'reorder down',
			{ section: 's1', index: 0 },
			{ section: 's1', index: 2 },
			['s1:bca', 's2:d', 's3:']
		],
		[
			'reorder up',
			{ section: 's1', index: 2 },
			{ section: 's1', index: 0 },
			['s1:cab', 's2:d', 's3:']
		],
		['no-op', { section: 's1', index: 1 }, { section: 's1', index: 1 }, ['s1:abc', 's2:d', 's3:']],
		[
			'to other section, first',
			{ section: 's1', index: 1 },
			{ section: 's2', index: 0 },
			['s1:ac', 's2:bd', 's3:']
		],
		[
			'to other section, last',
			{ section: 's1', index: 1 },
			{ section: 's2', index: 1 },
			['s1:ac', 's2:db', 's3:']
		],
		[
			'into empty section',
			{ section: 's2', index: 0 },
			{ section: 's3', index: 0 },
			['s1:abc', 's2:', 's3:d']
		]
	];
	it.each(cases)('%s', (_, from, to, want) => {
		const d = doc();
		expect(ids(moveCard(d, from, to))).toEqual(want);
		expect(ids(d)).toEqual(['s1:abc', 's2:d', 's3:']); // not mutated
	});

	const bad: [string, CardPos, CardPos][] = [
		['unknown section', { section: 'x', index: 0 }, { section: 's1', index: 0 }],
		['from past the end', { section: 's1', index: 3 }, { section: 's1', index: 0 }],
		['negative to', { section: 's1', index: 0 }, { section: 's1', index: -1 }],
		['to past the end', { section: 's1', index: 0 }, { section: 's2', index: 2 }],
		['from in empty section', { section: 's3', index: 0 }, { section: 's1', index: 0 }]
	];
	it.each(bad)('rejects %s', (_, from, to) => {
		expect(() => moveCard(doc(), from, to)).toThrow(RangeError);
	});
});

describe('moveSection', () => {
	const cases: [number, number, string[]][] = [
		[0, 2, ['s2', 's3', 's1']],
		[2, 0, ['s3', 's1', 's2']],
		[1, 1, ['s1', 's2', 's3']]
	];
	it.each(cases)('%i → %i', (from, to, want) => {
		const d = doc();
		expect(moveSection(d, 'b1', from, to).boards[0].sections.map((s) => s.id)).toEqual(want);
		expect(d.boards[0].sections.map((s) => s.id)).toEqual(['s1', 's2', 's3']);
	});

	it.each([
		['b1', 3, 0],
		['b1', 0, 3],
		['b1', -1, 0],
		['nope', 0, 1]
	] as const)('rejects board %s %i → %i', (board, from, to) => {
		expect(() => moveSection(doc(), board, from, to)).toThrow(RangeError);
	});
});
