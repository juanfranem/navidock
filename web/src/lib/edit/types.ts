import type { CardVariant, LinkOptions, SectionLayout } from '#lib/config/types.js';

/** What the card form edits. */
export interface CardValue {
	options: LinkOptions;
	w: number;
	h: number;
	variant: CardVariant;
}

export interface SectionValue {
	title: string;
	span: number;
	layout: SectionLayout;
}

export interface BoardValue {
	title: string;
	slug: string;
}
