import type { AuthError } from '#lib/api/auth.js';
import type { MessageKey } from '#lib/i18n/index.js';

export type Message = { key: MessageKey; params?: Record<string, number> };

/** The translated message for a failed auth call. */
export function authMessage(error: AuthError): Message {
	switch (error.kind) {
		case 'invalid_credentials':
			return { key: 'auth.invalidCredentials' };
		case 'too_many_attempts':
			return {
				key: 'auth.tooMany',
				params: { minutes: Math.max(1, Math.ceil(error.retryAfter / 60)) }
			};
		case 'busy':
			return { key: 'auth.busy' };
		case 'unauthenticated':
			return { key: 'errors.unauthenticated' };
		case 'network':
			return { key: 'auth.failed' };
		case 'last_user':
			return { key: 'auth.lastUser' };
		case 'unknown_user':
			return { key: 'auth.unknownUser' };
		default:
			return { key: 'auth.error' };
	}
}

const ssoErrors: Record<string, MessageKey> = {
	expired: 'auth.ssoExpired',
	denied: 'auth.ssoDenied',
	failed: 'auth.ssoFailed',
	not_linked: 'auth.ssoNotLinked',
	already_linked: 'auth.ssoAlreadyLinked',
	login_disabled: 'auth.ssoLoginDisabled',
	unavailable: 'auth.ssoUnavailable',
	too_many_attempts: 'auth.ssoTooMany'
};

/** The message for a `sso_error` code from the sign-on callback (M3e). */
export function ssoErrorMessage(code: string): MessageKey {
	return Object.hasOwn(ssoErrors, code) ? ssoErrors[code] : 'auth.ssoFailed';
}

/** The message for a server field code (422 details). */
export function fieldMessage(code: string): MessageKey {
	switch (code) {
		case 'invalid_username':
			return 'auth.invalidUsername';
		case 'username_taken':
			return 'auth.usernameTaken';
		case 'password_too_short':
			return 'auth.passwordTooShort';
		case 'password_too_long':
			return 'auth.passwordTooLong';
	}
	return 'auth.error';
}
