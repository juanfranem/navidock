import { linkSSO, unlinkSSO } from '#lib/api/auth.js';
import { authMessage, type Message } from '#lib/auth/messages.js';

/**
 * Starts linking the signed-in account to the single sign-on provider (M3e):
 * the browser goes to the provider and comes back to `/?sso=linked` or an
 * `sso_error`. Returns the message to show when it cannot start. Loaded only
 * when the user picks the menu item.
 */
export async function startLink(go: (url: string) => void = (u) => location.assign(u)) {
	const r = await linkSSO();
	if (r.ok) {
		go(r.value);
		return null;
	}
	// 503: the provider cannot be reached.
	return r.error.kind === 'busy'
		? ({ key: 'auth.ssoUnavailable' } as Message)
		: authMessage(r.error);
}

/** Unlinks the signed-in account; the message to show if that failed. */
export async function unlink(): Promise<Message | null> {
	const r = await unlinkSSO();
	return r.ok ? null : authMessage(r.error);
}
