import { afterEach, describe, expect, it, vi } from 'vitest';
import { newId, slugify } from './ids.js';
import type { ConfigDocument } from './types.js';

const empty: ConfigDocument = { version: 1, boards: [] };

describe('newId', () => {
	afterEach(() => vi.restoreAllMocks());

	it('is 8 chars from the id alphabet', () => {
		for (let i = 0; i < 200; i++) expect(newId(empty)).toMatch(/^[A-Za-z0-9_-]{8}$/);
	});

	it('does not use crypto.randomUUID (plain HTTP has no secure context)', () => {
		const spy = vi.spyOn(crypto, 'randomUUID');
		newId(empty);
		expect(spy).not.toHaveBeenCalled();
	});

	it('skips ids already in the document', () => {
		const doc: ConfigDocument = {
			version: 1,
			boards: [{ id: 'AAAAAAAA', slug: 'a', title: 'A', sections: [] }]
		};
		let call = 0;
		vi.spyOn(crypto, 'getRandomValues').mockImplementation(
			<T extends ArrayBufferView | null>(a: T) => {
				// First draw maps to "AAAAAAAA" (taken), then to "BBBBBBBB".
				(a as unknown as Uint8Array).fill(call++ === 0 ? 0 : 1);
				return a;
			}
		);
		expect(newId(doc)).toBe('BBBBBBBB');
	});
});

describe('slugify', () => {
	it.each([
		['Home', [], 'home'],
		['Mi Salón de Juegos', [], 'mi-salon-de-juegos'],
		['  --Lab!! 2 ', [], 'lab-2'],
		['🎬', [], 'board'],
		['Home', ['home'], 'home-2'],
		['Home', ['home', 'home-2'], 'home-3'],
		['x'.repeat(50), [], 'x'.repeat(40)],
		['x'.repeat(50), ['x'.repeat(40)], 'x'.repeat(38) + '-2']
	])('%s (taken %j) → %s', (title, taken, want) => {
		const slug = slugify(title, taken);
		expect(slug).toBe(want);
		expect(slug).toMatch(/^[a-z0-9]+(-[a-z0-9]+)*$/);
	});
});
