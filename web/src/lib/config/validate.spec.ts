import { describe, expect, it } from 'vitest';
import cases from './testdata/cases.json';
import { validateBoard, validateLink, validateSection } from './validate.js';
import type { LinkOptions } from './types.js';

/** "LONG<n>" in a URL expands to n extra "a"s, to keep the fixture readable. */
function expand(o: LinkOptions): LinkOptions {
	return { ...o, url: o.url.replace(/LONG(\d+)/, (_, n: string) => 'a'.repeat(Number(n))) };
}

describe('validateLink (shared with Go: testdata/cases.json)', () => {
	it.each(cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		expect(validateLink(expand(c.options as LinkOptions))).toEqual(c.problems);
	});
});

describe('validateBoard', () => {
	it.each([
		[{ title: 'Home', slug: 'home' }, [], {}],
		[{ title: '', slug: 'home' }, [], { title: 'required' }],
		[{ title: 'Home', slug: 'Home' }, [], { slug: 'invalid_format' }],
		[{ title: 'Home', slug: 'a--b' }, [], { slug: 'invalid_format' }],
		[{ title: 'Home', slug: 'x'.repeat(41) }, [], { slug: 'invalid_format' }],
		[{ title: 'Home', slug: 'lab' }, ['lab'], { slug: 'duplicate' }]
	])('%j taken %j → %j', (b, taken, want) => {
		expect(validateBoard(b, taken)).toEqual(want);
	});
});

describe('validateSection', () => {
	it('title is optional but limited', () => {
		expect(validateSection({ title: '' })).toEqual({});
		expect(validateSection({ title: 'x'.repeat(101) })).toEqual({ title: 'too_long' });
	});
});
