import { describe, expect, it } from 'vitest';
import { canEdit, mustSignIn, showSignIn } from './rules';

const off = { enabled: false, guestView: false, user: null, sso: null };
const guest = { enabled: true, guestView: true, user: null, sso: null };
const closed = { enabled: true, guestView: false, user: null, sso: null };
const signedIn = {
	enabled: true,
	guestView: false,
	user: { name: 'ana', source: 'session' as const, linked: false },
	sso: null
};

describe('session rules', () => {
	it.each([
		['login off', off, false, true, false],
		['guest view, signed out', guest, false, false, true],
		['no guests, signed out', closed, true, false, true],
		['signed in', signedIn, false, true, false]
	])('%s', (_, s, must, edit, signIn) => {
		expect(mustSignIn(s)).toBe(must);
		expect(canEdit(s)).toBe(edit);
		expect(showSignIn(s)).toBe(signIn);
	});
});
