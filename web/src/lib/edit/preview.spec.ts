import { describe, expect, it } from 'vitest';
import { previewOptions, previewSource } from './preview.js';

describe('previewSource', () => {
	const cases: [string, string, boolean, boolean, string][] = [
		['link', 'link', false, false, 'options'],
		['link saved', 'link', true, true, 'options'],
		['clock', 'clock', false, false, 'options'],
		['note', 'note', true, false, 'options'],
		['saved integration with a value', 'pihole', true, true, 'value'],
		['saved integration without a value', 'pihole', true, false, 'picture'],
		['new integration', 'pihole', false, false, 'picture'],
		['new integration with a stale value', 'pihole', false, true, 'picture'],
		['saved card with a list view', 'pihole', true, true, 'value']
	];
	it.each(cases)('%s', (_n, type, saved, hasValue, want) => {
		expect(previewSource({ type, view: 'list' }, saved, hasValue)).toBe(want);
	});
	it('saved image view (camera) never refreshes in the preview', () => {
		expect(previewSource({ type: 'camera', view: 'image' }, true, true)).toBe('picture');
	});
});

describe('previewOptions', () => {
	it('drops a remote image icon from a link', () => {
		expect(previewOptions('link', { label: 'a', icon: 'https://x.test/i.png' })).toEqual({
			label: 'a',
			icon: undefined
		});
	});
	it('keeps emoji icons', () => {
		const o = { label: 'a', icon: '🏠' };
		expect(previewOptions('link', o)).toEqual(o);
	});
	it('drops remote icons from bookmarks', () => {
		const out = previewOptions('bookmarks', {
			links: [
				{ label: 'a', icon: 'http://x.test/i.png' },
				{ label: 'b', icon: '🏠' }
			]
		}) as { links: { icon?: string }[] };
		expect(out.links.map((l) => l.icon)).toEqual([undefined, '🏠']);
	});
	it('leaves other types alone', () => {
		const o = { text: 'x' };
		expect(previewOptions('note', o)).toBe(o);
	});
});
