import type { LinkOptions } from '#lib/config/types.js';

/** What the card form edits. */
export interface CardValue {
	options: LinkOptions;
	w: number;
	h: number;
}

export interface SectionValue {
	title: string;
	span: number;
}

export interface BoardValue {
	title: string;
	slug: string;
}
