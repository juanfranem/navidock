import { describe, expect, it } from 'vitest';
import type { Session } from '#lib/api/session.js';
import { SECTIONS, sectionFrom, visibleSections } from './sections.js';

const session = (over: Partial<Session>): Session => ({
	enabled: false,
	guestView: false,
	user: null,
	sso: null,
	...over
});

describe('sectionFrom', () => {
	it.each([
		[undefined, 'general'],
		['', 'general'],
		['general', 'general'],
		['appearance', 'appearance'],
		['css', 'css'],
		['nope', 'general'],
		['toString', 'general']
	])('%j -> %s', (path, want) => {
		expect(sectionFrom(path)).toBe(want);
	});
});

describe('visibleSections', () => {
	const user = { name: 'a', source: 'session', linked: false } as Session['user'];
	it.each([
		['login off', session({}), false, SECTIONS],
		['signed in', session({ enabled: true, user }), false, SECTIONS],
		['no session', session({ enabled: true }), false, []],
		['guest view', session({ enabled: true, guestView: true }), false, []],
		['guest copy', session({}), true, []]
	])('%s', (_, s, redacted, want) => {
		expect(visibleSections(s, redacted)).toEqual(want);
	});
});
