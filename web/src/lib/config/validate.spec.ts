import { describe, expect, it } from 'vitest';
import { isTimeZone } from '#lib/components/cards/clock.js';
import cases from './testdata/cases.json';
import hostCases from './testdata/host-cases.json';
import iconCases from './testdata/section-icons.json';
import {
	validateBoard,
	validateBookmarks,
	validateClock,
	validateCountdown,
	validateEmbed,
	validateLink,
	validateNote,
	validateSearch,
	validateSection
} from './validate.js';
import type {
	BookmarksOptions,
	CountdownOptions,
	EmbedOptions,
	LinkOptions,
	NoteOptions
} from './types.js';

/** "LONG<n>" in a URL expands to n extra "a"s, to keep the fixture readable. */
function expand(o: LinkOptions): LinkOptions {
	return { ...o, url: o.url.replace(/LONG(\d+)/, (_, n: string) => 'a'.repeat(Number(n))) };
}

describe('validateLink (shared with Go: testdata/cases.json)', () => {
	it.each(cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		expect(validateLink(expand(c.options as LinkOptions))).toEqual(c.problems);
	});
});

/**
 * "LONG<n>" is n letters "a", "RUNE<n>" is n letters "é", at any depth; {REPEAT: n, of: x}
 * is n copies of x (same tokens as the Go test).
 */
function expandToken(v: unknown): unknown {
	if (typeof v === 'string') {
		return v.replace(/(LONG|RUNE)(\d+)/g, (_, kind: string, n: string) =>
			(kind === 'LONG' ? 'a' : 'é').repeat(Number(n))
		);
	}
	if (Array.isArray(v)) return v.map(expandToken);
	if (v && typeof v === 'object') {
		const o = v as Record<string, unknown>;
		if (typeof o.REPEAT === 'number') {
			return Array.from({ length: o.REPEAT }, () => expandToken(structuredClone(o.of)));
		}
		return Object.fromEntries(Object.entries(o).map(([k, x]) => [k, expandToken(x)]));
	}
	return v;
}

describe('validateClock / validateNote / validateBookmarks / validateSearch (shared with Go: testdata/host-cases.json)', () => {
	it.each(hostCases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		const options = expandToken(c.options) as Record<string, unknown>;
		const got =
			c.type === 'clock'
				? validateClock(options)
				: c.type === 'countdown'
					? validateCountdown(options as unknown as CountdownOptions)
					: c.type === 'embed'
						? validateEmbed(options as unknown as EmbedOptions)
						: c.type === 'bookmarks'
							? validateBookmarks(options as unknown as BookmarksOptions)
							: c.type === 'search'
								? validateSearch(options)
								: validateNote(options as unknown as NoteOptions);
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

describe('validateSection icon (shared with Go: testdata/section-icons.json)', () => {
	it.each(iconCases.cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		expect(validateSection({ title: 'x', icon: c.icon })).toEqual(
			c.problem ? { icon: c.problem } : {}
		);
	});
});
