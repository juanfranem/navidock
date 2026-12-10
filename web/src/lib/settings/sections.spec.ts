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
		['users', 'users'],
		['connections', 'connections'],
		['plugins', 'plugins'],
		['nope', 'general'],
		['toString', 'general']
	])('%j -> %s', (path, want) => {
		expect(sectionFrom(path)).toBe(want);
	});

	it('shows General for a section the visitor does not have', () => {
		expect(sectionFrom('plugins', ['general', 'users'])).toBe('general');
		expect(sectionFrom('users', ['general', 'users'])).toBe('users');
	});
});

describe('visibleSections', () => {
	const user = { name: 'a', source: 'session', linked: false } as Session['user'];
	const base = ['general', 'appearance', 'css', 'users'];
	it.each([
		['login off: no plugins, no connections', session({}), false, false, base],
		['signed in: plugins', session({ enabled: true, user }), false, false, [...base, 'plugins']],
		[
			'connections when an integration has one',
			session({}),
			false,
			true,
			[...base.slice(0, 3), 'connections', 'users']
		],
		[
			'everything',
			session({ enabled: true, user }),
			false,
			true,
			['general', 'appearance', 'css', 'connections', 'users', 'plugins']
		],
		['no session', session({ enabled: true }), false, true, []],
		['guest view', session({ enabled: true, guestView: true }), false, true, []],
		['guest copy', session({}), true, true, []]
	])('%s', (_, s, redacted, connections, want) => {
		expect(visibleSections(s, redacted, connections)).toEqual(want);
	});
	it('lists every section the page can show', () => {
		expect([...SECTIONS].sort()).toEqual(
			['appearance', 'connections', 'css', 'general', 'plugins', 'users'].sort()
		);
	});
});
