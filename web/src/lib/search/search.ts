// Quick search (M22m): a flat index built from the document the page already
// has, and a simple substring ranking. No request, no storage, no dependency.
import { safeHref } from '#lib/config/links.js';
import type { BookmarksOptions, ConfigDocument, LinkOptions } from '#lib/config/types.js';

export type SearchKind = 'board' | 'link' | 'bookmark';

export interface SearchEntry {
	kind: SearchKind;
	/** The kind's translated name, from the `label` given to searchIndex. */
	kindLabel: string;
	title: string;
	/** The title of the board the entry is on (a board's own title for boards). */
	board: string;
	/** A board's slug, or the http(s) address of a link. */
	target: string;
	/** Links only: the card's own "open in a new tab" setting. */
	newTab: boolean;
}

export const MAX_RESULTS = 20;

export function searchIndex(
	doc: ConfigDocument | undefined,
	label: (kind: SearchKind) => string
): SearchEntry[] {
	if (!doc) return [];
	const out: SearchEntry[] = [];
	for (const b of doc.boards) {
		out.push({
			kind: 'board',
			kindLabel: label('board'),
			title: b.title,
			board: b.title,
			target: b.slug,
			newTab: false
		});
	}
	for (const b of doc.boards) {
		for (const s of b.sections) {
			for (const c of s.cards) {
				if (c.type === 'link') {
					const o = c.options as LinkOptions;
					const href = safeHref(o.url);
					if (!href) continue;
					out.push({
						kind: 'link',
						kindLabel: label('link'),
						title: o.label,
						board: b.title,
						target: href,
						newTab: o.newTab === true
					});
				} else if (c.type === 'bookmarks') {
					for (const l of (c.options as BookmarksOptions).links) {
						const href = safeHref(l.url);
						if (!href) continue;
						out.push({
							kind: 'bookmark',
							kindLabel: label('bookmark'),
							title: l.label,
							board: b.title,
							target: href,
							newTab: false
						});
					}
				}
			}
		}
	}
	return out;
}

/** Lower case, without accents, so "Médiá" and "media" are the same. */
function fold(s: string): string {
	return s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}

/** 0 = starts with the query, 1 = a word does, 2 = it appears inside, -1 = no match. */
function rankOf(title: string, q: string): number {
	const i = title.indexOf(q);
	if (i < 0) return -1;
	if (i === 0) return 0;
	return /[^\p{L}\p{N}]/u.test(title[i - 1]) ? 1 : 2;
}

export function searchRank(index: SearchEntry[], query: string): SearchEntry[] {
	const q = fold(query.trim());
	if (q === '') return index.filter((e) => e.kind === 'board').slice(0, MAX_RESULTS);
	const groups: SearchEntry[][] = [[], [], []];
	for (const e of index) {
		const r = rankOf(fold(e.title), q);
		if (r >= 0) groups[r].push(e);
	}
	return groups.flat().slice(0, MAX_RESULTS);
}
