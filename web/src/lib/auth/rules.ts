import type { Session } from '#lib/api/session.js';

/** Visitors who may not even view the dashboard go to the sign-in page. */
export function mustSignIn(s: Session): boolean {
	return s.enabled && !s.user && !s.guestView;
}

/** Editing needs a signed-in user while login is on (ADR 0013 Q1). */
export function canEdit(s: Session): boolean {
	return !s.enabled || s.user !== null;
}

/** Guests viewing the dashboard get a "Sign in" link. */
export function showSignIn(s: Session): boolean {
	return s.enabled && !s.user;
}
