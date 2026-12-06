import type { ConfigDocument } from '#lib/config/types.js';

/** The board/section/card a server problem path points at, plus the field. */
export interface Located {
	board?: string;
	section?: string;
	card?: string;
	/** Human-readable trail, e.g. "Home › Media › Jellyfin". */
	where: string[];
	field: string;
}

const STEP = /^(boards|sections|cards)\[(\d+)\]\.?/;

/**
 * Maps a server path like `boards[0].sections[1].cards[2].options.url` to the
 * ids and titles in `doc`. Unknown or out-of-range parts stop the walk.
 */
export function locate(doc: ConfigDocument, path: string, untitled: string): Located {
	const out: Located = { where: [], field: '' };
	let rest = path;
	let m: RegExpExecArray | null;
	while ((m = STEP.exec(rest))) {
		const i = Number(m[2]);
		if (m[1] === 'boards') {
			const b = doc.boards[i];
			if (!b) break;
			out.board = b.id;
			out.where.push(b.title);
		} else if (m[1] === 'sections') {
			const s = doc.boards.find((b) => b.id === out.board)?.sections[i];
			if (!s) break;
			out.section = s.id;
			out.where.push(s.title || untitled);
		} else {
			const c = doc.boards
				.find((b) => b.id === out.board)
				?.sections.find((s) => s.id === out.section)?.cards[i];
			if (!c) break;
			out.card = c.id;
			const label = (c.options as { label?: unknown } | null)?.label;
			out.where.push(typeof label === 'string' && label ? label : c.id);
		}
		rest = rest.slice(m[0].length);
	}
	out.field = rest;
	return out;
}
