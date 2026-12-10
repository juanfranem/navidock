import { describe, expect, it } from 'vitest';
import shared from '../config/testdata/section-icons.json';
import { GLYPHS, GLYPH_IDS } from './glyphs.js';

describe('glyphs', () => {
	it('has the ids of the shared list (the Go list), in the picker order', () => {
		expect([...GLYPH_IDS]).toEqual(shared.ids);
		expect(GLYPH_IDS).toHaveLength(24);
	});

	it.each(shared.ids)('%s has path data', (id) => {
		const d = GLYPHS[id as keyof typeof GLYPHS];
		expect(d).toMatch(/^[Mm]/);
		expect(d.length).toBeGreaterThan(10);
	});
});
