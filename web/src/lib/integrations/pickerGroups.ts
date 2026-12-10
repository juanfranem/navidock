import type { Manifest } from '#lib/api/integrations.js';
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

/** A service of the picker's first step: its name and the card types it offers. */
export interface PickerService {
	manifest: Manifest;
	name: string;
	entries: CardEntry[];
}

export interface PickerServiceGroup {
	category: GroupId;
	services: PickerService[];
}

/**
 * The services of the picker's first step (M22h) by category in docs order (a
 * plugin goes under "other"), each with its card types in catalog order.
 * `label` names a service. `query` keeps the services whose name or id, or one
 * of whose card titles (`title`), contains it, ignoring case and surrounding
 * spaces; a kept service lists all its cards.
 */
export function pickerServices(
	entries: CardEntry[],
	query: string,
	label: (m: Manifest) => string,
	title: (e: CardEntry) => string = (e) => e.spec.type
): PickerServiceGroup[] {
	const q = query.trim().toLowerCase();
	const byId = new Map<string, PickerService>();
	for (const e of entries) {
		const found = byId.get(e.manifest.id);
		if (found) found.entries.push(e);
		else byId.set(e.manifest.id, { manifest: e.manifest, name: label(e.manifest), entries: [e] });
	}
	const groups = GROUP_ORDER.map((category): PickerServiceGroup => ({ category, services: [] }));
	for (const s of byId.values()) {
		const hit =
			q === '' ||
			[s.name, s.manifest.id, ...s.entries.map(title)].some((x) => x.toLowerCase().includes(q));
		if (hit) groups[GROUP_ORDER.indexOf(groupOf(s.entries[0]))].services.push(s);
	}
	return groups.filter((g) => g.services.length > 0);
}
