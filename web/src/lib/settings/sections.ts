import type { Session } from '#lib/api/session.js';
import { canEdit } from '#lib/auth/rules.js';

/** The settings sections that exist, in menu order (ADR 0088). */
export const SECTIONS = [
	'general',
	'appearance',
	'css',
	'connections',
	'users',
	'plugins'
] as const;
export type Section = (typeof SECTIONS)[number];

/**
 * The section a `/settings/<name>` path asks for; unknown names, and sections
 * outside `allowed`, show General.
 */
export function sectionFrom(
	name: string | undefined,
	allowed: readonly Section[] = SECTIONS
): Section {
	return allowed.find((s) => s === name) ?? 'general';
}

/**
 * The sections this visitor may open: the same condition that shows the
 * header's Edit button (signed in when login is on, and not the guest copy),
 * narrowed per section below.
 * The server still checks every write.
 */
export function visibleSections(
	session: Session,
	redacted: boolean,
	hasConnections: boolean
): readonly Section[] {
	if (!canEdit(session) || redacted) return [];
	return SECTIONS.filter((s) => {
		// The toolbar buttons these replace had the same conditions: Connections
		// when some integration has a connection, Plugins for a signed-in user
		// (the server enforces both).
		if (s === 'connections') return hasConnections;
		if (s === 'plugins') return session.user !== null;
		return true;
	});
}
