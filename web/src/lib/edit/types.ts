import type {
	CardVariant,
	BookmarksOptions,
	ClockOptions,
	CountdownOptions,
	LinkOptions,
	NoteOptions,
	SearchOptions,
	SectionLayout
} from '#lib/config/types.js';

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

/** What the clock card form edits. */
export interface ClockValue extends CardBase {
	type: 'clock';
	options: ClockOptions;
}

/** What the countdown card form edits. */
export interface CountdownValue extends CardBase {
	type: 'countdown';
	options: CountdownOptions;
}

/** What the note card form edits. */
export interface NoteValue extends CardBase {
	type: 'note';
	options: NoteOptions;
}

/** What the bookmarks card form edits. */
export interface BookmarksValue extends CardBase {
	type: 'bookmarks';
	options: BookmarksOptions;
}

/** What the search card form edits. */
export interface SearchValue extends CardBase {
	type: 'search';
	options: SearchOptions;
}

/** What the integration card form edits: options as the card type's fields describe them. */
export interface IntegrationValue extends CardBase {
	type: string;
	options: Record<string, unknown>;
}

/** What a card form edits. */
export type CardValue =
	| LinkValue
	| ClockValue
	| CountdownValue
	| NoteValue
	| BookmarksValue
	| SearchValue
	| IntegrationValue;

export interface SectionValue {
	title: string;
	span: number;
	layout: SectionLayout;
}

export interface BoardValue {
	title: string;
	slug: string;
}
