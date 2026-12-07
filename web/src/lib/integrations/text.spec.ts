import { describe, expect, it } from 'vitest';
import type { Manifest } from '#lib/api/integrations.js';
import { integrationText } from './text.js';

const manifest: Manifest = {
	id: 'demo',
	version: '1',
	contract: 1,
	cards: [],
	i18n: { en: { a: 'A', b: 'B' }, es: { a: 'Á' } }
};

describe('integrationText', () => {
	it.each([
		['es', 'a', 'Á'],
		['es', 'b', 'B'],
		['en', 'a', 'A'],
		['fr', 'a', 'A'],
		['es', 'missing', 'missing']
	])('%s %s → %s', (loc, key, want) => {
		expect(integrationText(manifest, key, loc)).toBe(want);
	});

	it('returns the key without a manifest', () => {
		expect(integrationText(undefined, 'x', 'en')).toBe('x');
	});

	it('ignores inherited names', () => {
		expect(integrationText(manifest, 'toString', 'en')).toBe('toString');
	});
});
