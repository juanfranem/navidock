import { linkSSO, unlinkSSO } from '#lib/api/auth.js';
import { authMessage, type Message } from '#lib/auth/messages.js';

/**
 * Starts linking the signed-in account to the single sign-on provider (M3e),
 * proven with its current password (#51): the browser goes to the provider
 * and comes back to `/?sso=linked` or an `sso_error`. Returns
 * 'wrong_password', or the message to show when it cannot start. Loaded
 * only when the user picks the menu item.
 */
export async function startLink(
	password: string,
	go: (url: string) => void = (u) => location.assign(u)
): Promise<Message | 'wrong_password' | null> {
	const r = await linkSSO(password);
	if (r.ok) {
		go(r.value);
		return null;
	}
	if (r.error.kind === 'invalid_credentials') return 'wrong_password';
	// The provider cannot be reached; a plain "busy" is NaviDock checking
	// other passwords and reads like it does at sign-in.
	return r.error.kind === 'busy' && r.error.sso
		? { key: 'auth.ssoUnavailable' }
		: authMessage(r.error);
}

/** Unlinks the signed-in account; the message to show if that failed. */
export async function unlink(): Promise<Message | null> {
	const r = await unlinkSSO();
	return r.ok ? null : authMessage(r.error);
}
