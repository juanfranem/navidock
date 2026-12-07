/** The login state from GET /api/auth/session (ADR 0012). */
/** source: 'proxy' when a trusted reverse proxy named the user (M3d). */
/** linked: the user's account is linked to the single sign-on provider (M3e). */
export type SessionUser = { name: string; source: 'session' | 'proxy'; linked: boolean };
/** sso: the single sign-on provider, when one is configured (M3e). */
export type Session = {
	enabled: boolean;
	guestView: boolean;
	user: SessionUser | null;
	sso: { name: string } | null;
};

const loginOff: Session = { enabled: false, guestView: false, user: null, sso: null };

/**
 * Asks whether login is on and who is signed in. Never throws: on any
 * failure it reports login off, so the dashboard still loads; protected
 * calls then answer 401 if login really is on.
 */
export async function getSession(fetcher: typeof fetch = fetch): Promise<Session> {
	try {
		const res = await fetcher('/api/auth/session', { cache: 'no-store' });
		if (!res.ok) return loginOff;
		const body = (await res.json()) as {
			enabled?: unknown;
			guestView?: unknown;
			user?: unknown;
			sso?: unknown;
		};
		if (typeof body.enabled !== 'boolean') return loginOff;
		const user = body.user as
			{ name?: unknown; source?: unknown; linked?: unknown } | null | undefined;
		const sso = body.sso as { name?: unknown } | null | undefined;
		return {
			enabled: body.enabled,
			guestView: body.guestView === true,
			user:
				user && typeof user.name === 'string'
					? {
							name: user.name,
							source: user.source === 'proxy' ? 'proxy' : 'session',
							linked: user.linked === true
						}
					: null,
			sso: sso && typeof sso.name === 'string' ? { name: sso.name } : null
		};
	} catch {
		return loginOff;
	}
}
