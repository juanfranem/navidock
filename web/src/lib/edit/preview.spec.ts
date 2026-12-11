import { describe, expect, it } from 'vitest';
import { previewSource } from './preview.js';

describe('previewSource', () => {
	const cases: [string, string, boolean, boolean, string][] = [
		['link', 'link', false, false, 'options'],
		['link saved', 'link', true, true, 'options'],
		['clock', 'clock', false, false, 'options'],
		['note', 'note', true, false, 'options'],
		['saved integration with a value', 'pihole', true, true, 'value'],
		['saved integration without a value', 'pihole', true, false, 'picture'],
		['new integration', 'pihole', false, false, 'picture'],
		['new integration with a stale value', 'pihole', false, true, 'picture']
	];
	it.each(cases)('%s', (_n, type, saved, hasValue, want) => {
		expect(previewSource({ type }, saved, hasValue)).toBe(want);
	});
});
