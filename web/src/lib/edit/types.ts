import type { CardVariant, LinkOptions, SectionLayout } from '#lib/config/types.js';

interface CardBase {
	w: number;
	h: number;
	variant: CardVariant;
}

/** What the link card form edits. */
export interface LinkValue extends CardBase {
	type: 'link';
	options: LinkOptions;
}

/** What the integration card form edits: options as the card type's fields describe them. */
export interface IntegrationValue extends CardBase {
	type: string;
	options: Record<string, unknown>;
}

/** What a card form edits. */
export type CardValue = LinkValue | IntegrationValue;

export interface SectionValue {
	title: string;
	span: number;
	layout: SectionLayout;
}

export interface BoardValue {
	title: string;
	slug: string;
}
