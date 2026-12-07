import type { ConfigDocument } from './types.js';

const ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-';

/**
 * A new 8-char id, unique among the ids already in `doc`. Uses
 * crypto.getRandomValues, which (unlike randomUUID) also works over plain
 * HTTP on a LAN address.
 */
export function newId(doc: ConfigDocument): string {
	const taken = allIds(doc);
	for (;;) {
		const bytes = crypto.getRandomValues(new Uint8Array(8));
		// 64 symbols: the low 6 bits of each byte map uniformly.
		const id = Array.from(bytes, (b) => ALPHABET[b & 63]).join('');
		if (!taken.has(id)) return id;
	}
}

function allIds(doc: ConfigDocument): Set<string> {
	const ids = new Set<string>((doc.connections ?? []).map((c) => c.id));
	for (const b of doc.boards) {
		ids.add(b.id);
		for (const s of b.sections) {
			ids.add(s.id);
			for (const c of s.cards) ids.add(c.id);
		}
	}
	return ids;
}

/**
 * A board slug from a title: lowercase ASCII, words joined by "-", at most 40
 * chars, with "-2", "-3"… added when `taken` already has it.
 */
export function slugify(title: string, taken: Iterable<string>): string {
	const base =
		title
			.normalize('NFD')
			.replace(/\p{M}/gu, '')
			.toLowerCase()
			.replace(/[^a-z0-9]+/g, '-')
			.replace(/^-+|-+$/g, '')
			.slice(0, 40)
			.replace(/-+$/, '') || 'board';
	const used = new Set(taken);
	if (!used.has(base)) return base;
	for (let n = 2; ; n++) {
		const suffix = `-${n}`;
		const slug = base.slice(0, 40 - suffix.length).replace(/-+$/, '') + suffix;
		if (!used.has(slug)) return slug;
	}
}
