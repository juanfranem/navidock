import { readdirSync, statSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import fixtures from '../../../screenshots/fixtures/cards.json';
import { cardPicture } from './cardPictures.js';

const FOLDER = new URL('../../../../docs/images/cards/', import.meta.url);

describe('cardPicture (M22h, ADR 0090)', () => {
	it('has a same-origin picture for every card type of the fixture, host cards included', () => {
		const types = Object.keys(fixtures);
		expect(types.length).toBeGreaterThan(100);
		for (const type of ['link', 'clock', 'countdown', 'embed', 'note', 'bookmarks', 'search']) {
			expect(types).toContain(type);
		}
		const missing = types.filter((t) => !/^\/.+\.png(\?no-inline)?$/.test(cardPicture(t) ?? ''));
		expect(missing).toEqual([]);
	});

	it.each(['', 'nope', 'plugin.card', 'sonarr', '../x'])('has none for %j', (type) => {
		expect(cardPicture(type)).toBeUndefined();
	});

	it('keeps the pictures folder under 2.5 MB', () => {
		const bytes = readdirSync(FOLDER).reduce((n, f) => n + statSync(new URL(f, FOLDER)).size, 0);
		expect(bytes).toBeLessThan(2.5 * 1024 * 1024);
	});
});
