import type { CardEntry } from './catalog.svelte.js';

/** The categories of internal/integration.Categories (ADR 0070), then "other". */
export const GROUP_ORDER = [
	'media',
	'arr',
	'downloads',
	'network',
	'server',
	'monitoring',
	'home',
	'apps',
	'info',
	'other'
] as const;

export type GroupId = (typeof GROUP_ORDER)[number];

export interface PickerGroup {
	category: GroupId;
	entries: CardEntry[];
}

function groupOf(e: CardEntry): GroupId {
	const c = e.manifest.category;
	return GROUP_ORDER.find((g) => g === c && g !== 'other') ?? 'other';
}

/**
 * The card types of the picker by category, in docs order; a type without a
 * known category (a plugin) goes under "other". `query` keeps the entries
 * whose title, type or integration id contains it, ignoring case.
 */
export function groupEntries(
	entries: CardEntry[],
	query: string,
	title: (e: CardEntry) => string
): PickerGroup[] {
	const q = query.trim().toLowerCase();
	const hit = (e: CardEntry) =>
		q === '' || [title(e), e.spec.type, e.manifest.id].some((s) => s.toLowerCase().includes(q));
	const groups = GROUP_ORDER.map((category): PickerGroup => ({ category, entries: [] }));
	for (const e of entries) {
		if (hit(e)) groups[GROUP_ORDER.indexOf(groupOf(e))].entries.push(e);
	}
	return groups.filter((g) => g.entries.length > 0);
}
