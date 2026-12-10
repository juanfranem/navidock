import type { Session } from '#lib/api/session.js';
import { canEdit } from '#lib/auth/rules.js';

/** The settings sections that exist, in menu order (ADR 0088). */
export const SECTIONS = ['general', 'appearance', 'css'] as const;
export type Section = (typeof SECTIONS)[number];

/** The section a `/settings/<name>` path asks for; unknown names show General. */
export function sectionFrom(name: string | undefined): Section {
	return SECTIONS.find((s) => s === name) ?? 'general';
}

/**
 * The sections this visitor may open: the same condition that shows the
 * header's Edit button (signed in when login is on, and not the guest copy).
 * The server still checks every write.
 */
export function visibleSections(session: Session, redacted: boolean): readonly Section[] {
	return canEdit(session) && !redacted ? SECTIONS : [];
}
