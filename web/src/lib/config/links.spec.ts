import { describe, expect, it } from 'vitest';
import { iconKind, safeHref } from './links';

describe('safeHref', () => {
	it.each([
		['https://jf.lan', 'https://jf.lan'],
		['http://10.0.0.2:8096/web', 'http://10.0.0.2:8096/web'],
		['HTTP://j.lan', 'HTTP://j.lan'],
		['javascript:alert(1)', undefined],
		['JaVaScRiPt:alert(1)', undefined],
		['data:text/html,hi', undefined],
		['/admin', undefined],
		['jellyfin.lan', undefined],
		['http://', undefined],
		['', undefined]
	])('%s -> %s', (url, want) => {
		expect(safeHref(url)).toBe(want);
	});
});

describe('iconKind', () => {
	it.each([
		['https://cdn.example/j.svg', 'image'],
		['HTTPS://cdn.example/j.svg', 'image'],
		['🎬', 'text'],
		['JF', 'text'],
		['', 'letter'],
		[undefined, 'letter'],
		['javascript:alert(1)', 'letter'],
		['data:image/png,x', 'letter']
	])('%s -> %s', (icon, want) => {
		expect(iconKind(icon)).toBe(want);
	});

	it('shows the letter instead of a remote image when remote icons are blocked', () => {
		expect(iconKind('https://cdn.example/j.svg', true)).toBe('letter');
		expect(iconKind('🎬', true)).toBe('text');
		expect(iconKind('', true)).toBe('letter');
	});
});
