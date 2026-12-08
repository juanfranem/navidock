import { describe, expect, it } from 'vitest';
import { isTimeZone } from '#lib/components/cards/clock.js';
import cases from './testdata/cases.json';
import hostCases from './testdata/host-cases.json';
import {
	validateBoard,
	validateClock,
	validateLink,
	validateNote,
	validateSection
} from './validate.js';
import type { LinkOptions, NoteOptions } from './types.js';

/** "LONG<n>" in a URL expands to n extra "a"s, to keep the fixture readable. */
function expand(o: LinkOptions): LinkOptions {
	return { ...o, url: o.url.replace(/LONG(\d+)/, (_, n: string) => 'a'.repeat(Number(n))) };
}

describe('validateLink (shared with Go: testdata/cases.json)', () => {
	it.each(cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		expect(validateLink(expand(c.options as LinkOptions))).toEqual(c.problems);
	});
});

/** "LONG<n>" is n letters "a", "RUNE<n>" is n letters "é" (same tokens as the Go test). */
function expandToken(v: unknown): unknown {
	const m = typeof v === 'string' ? /^(LONG|RUNE)(\d+)$/.exec(v) : null;
	return m ? (m[1] === 'LONG' ? 'a' : 'é').repeat(Number(m[2])) : v;
}

describe('validateClock / validateNote (shared with Go: testdata/host-cases.json)', () => {
	it.each(hostCases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		const options = Object.fromEntries(
			Object.entries(c.options).map(([k, v]) => [k, expandToken(v)])
		);
		const got =
			c.type === 'clock' ? validateClock(options) : validateNote(options as unknown as NoteOptions);
		expect(got).toEqual(c.problems);
	});

	it('timeZone names the browser does not know are refused apart from the shared shape rules', () => {
		expect(validateClock({ timeZone: 'Mars/Olympus' }, isTimeZone)).toEqual({
			timeZone: 'unknown_time_zone'
		});
		expect(validateClock({ timeZone: 'Europe/Madrid' }, isTimeZone)).toEqual({});
		expect(validateClock({ timeZone: 'Europe Madrid' }, isTimeZone)).toEqual({
			timeZone: 'invalid_format'
		});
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
