import { describe, expect, it } from 'vitest';
import { authMessage, fieldMessage, ssoErrorMessage } from './messages';

describe('authMessage', () => {
	it.each([
		[{ kind: 'invalid_credentials' }, { key: 'auth.invalidCredentials' }],
		[
			{ kind: 'too_many_attempts', retryAfter: 900 },
			{ key: 'auth.tooMany', params: { minutes: 15 } }
		],
		[
			{ kind: 'too_many_attempts', retryAfter: 1 },
			{ key: 'auth.tooMany', params: { minutes: 1 } }
		],
		[{ kind: 'busy' }, { key: 'auth.busy' }],
		[{ kind: 'network' }, { key: 'auth.failed' }],
		[{ kind: 'http', status: 500 }, { key: 'auth.error' }],
		[{ kind: 'forbidden' }, { key: 'auth.error' }],
		[{ kind: 'unauthenticated' }, { key: 'errors.unauthenticated' }],
		[{ kind: 'last_user' }, { key: 'auth.lastUser' }],
		[{ kind: 'unknown_user' }, { key: 'auth.unknownUser' }]
	] as const)('%o', (error, want) => {
		expect(authMessage(error)).toEqual(want);
	});
});

describe('fieldMessage', () => {
	it('maps server field codes', () => {
		expect(fieldMessage('invalid_username')).toBe('auth.invalidUsername');
		expect(fieldMessage('password_too_short')).toBe('auth.passwordTooShort');
		expect(fieldMessage('password_too_long')).toBe('auth.passwordTooLong');
		expect(fieldMessage('username_taken')).toBe('auth.usernameTaken');
		expect(fieldMessage('other')).toBe('auth.error');
	});
});

describe('ssoErrorMessage', () => {
	it.each([
		['expired', 'auth.ssoExpired'],
		['denied', 'auth.ssoDenied'],
		['failed', 'auth.ssoFailed'],
		['not_linked', 'auth.ssoNotLinked'],
		['already_linked', 'auth.ssoAlreadyLinked'],
		['login_disabled', 'auth.ssoLoginDisabled'],
		['unavailable', 'auth.ssoUnavailable'],
		['something-else', 'auth.ssoFailed'],
		['toString', 'auth.ssoFailed']
	])('%s → %s', (code, key) => {
		expect(ssoErrorMessage(code)).toBe(key);
	});
});
