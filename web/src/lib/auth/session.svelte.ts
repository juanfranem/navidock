import { getSession, type Session } from '#lib/api/session.js';

/** The login state shared by every page; reloaded after sign in/out. */
class SessionState {
	current = $state<Session>({ enabled: false, guestView: false, user: null, sso: null });
	loaded = $state(false);

	async load(): Promise<Session> {
		this.current = await getSession();
		this.loaded = true;
		return this.current;
	}
}

export const sessionState = new SessionState();
