import type { ConfigDocument } from './types.js';

/** A card position: the section that holds it and its index in that section. */
export interface CardPos {
	section: string;
	index: number;
}

/**
 * Returns a new document with the card at `from` moved to `to`. `to.index` is
 * the index in the target section after the card is taken out. Throws on an
 * unknown section or an index out of range; never mutates `doc`.
 */
export function moveCard(doc: ConfigDocument, from: CardPos, to: CardPos): ConfigDocument {
	const next = structuredClone(doc);
	const sections = next.boards.flatMap((b) => b.sections);
	const src = sections.find((s) => s.id === from.section);
	const dst = sections.find((s) => s.id === to.section);
	if (!src || !dst) throw new RangeError('unknown section');
	if (!inRange(from.index, src.cards.length - 1)) throw new RangeError('from index out of range');
	const [card] = src.cards.splice(from.index, 1);
	if (!inRange(to.index, dst.cards.length)) throw new RangeError('to index out of range');
	dst.cards.splice(to.index, 0, card);
	return next;
}

/** Returns a new document with a board's section moved from one index to another. */
export function moveSection(
	doc: ConfigDocument,
	boardId: string,
	from: number,
	to: number
): ConfigDocument {
	const next = structuredClone(doc);
	const board = next.boards.find((b) => b.id === boardId);
	if (!board) throw new RangeError('unknown board');
	const last = board.sections.length - 1;
	if (!inRange(from, last) || !inRange(to, last)) throw new RangeError('index out of range');
	const [section] = board.sections.splice(from, 1);
	board.sections.splice(to, 0, section);
	return next;
}

function inRange(i: number, max: number): boolean {
	return Number.isInteger(i) && i >= 0 && i <= max;
}
