/** The login state from GET /api/auth/session (ADR 0012). */
/** source: 'proxy' when a trusted reverse proxy named the user (M3d). */
export type SessionUser = { name: string; source: 'session' | 'proxy' };
export type Session = { enabled: boolean; guestView: boolean; user: SessionUser | null };

const loginOff: Session = { enabled: false, guestView: false, user: null };

/**
 * Asks whether login is on and who is signed in. Never throws: on any
 * failure it reports login off, so the dashboard still loads; protected
 * calls then answer 401 if login really is on.
 */
export async function getSession(fetcher: typeof fetch = fetch): Promise<Session> {
	try {
		const res = await fetcher('/api/auth/session', { cache: 'no-store' });
		if (!res.ok) return loginOff;
		const body = (await res.json()) as { enabled?: unknown; guestView?: unknown; user?: unknown };
		if (typeof body.enabled !== 'boolean') return loginOff;
		const user = body.user as { name?: unknown; source?: unknown } | null | undefined;
		return {
			enabled: body.enabled,
			guestView: body.guestView === true,
			user:
				user && typeof user.name === 'string'
					? { name: user.name, source: user.source === 'proxy' ? 'proxy' : 'session' }
					: null
		};
	} catch {
		return loginOff;
	}
}
