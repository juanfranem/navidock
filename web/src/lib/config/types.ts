// Mirrors the config document schema v10 (docs/adr/0004, 0009, 0010, 0011, 0023, 0057). Kept by hand: the
// document is small and the Go side is the source of truth for validation.
import type { Theme } from '#lib/theme/tokens.js';

export interface ConfigDocument {
	version: number;
	settings?: Settings;
	/** Connections shared by integration cards (schema v9, ADR 0023). */
	connections?: Connection[];
	boards: Board[];
}

/** A named connection to a service; its secret is never part of the document. */
export interface Connection {
	id: string;
	integration: string;
	name: string;
	insecureTls?: boolean;
	options: Record<string, unknown>;
}

export interface Settings {
	/** Show a letter instead of loading icon images from other sites. */
	blockRemoteIcons?: boolean;
	/** Colour scheme and colour overrides (M2a, ADR 0009). */
	theme?: Theme;
	/** The user's own CSS, served as /api/custom.css (M2c, ADR 0011). */
	customCss?: string;
}

export interface Board {
	id: string;
	slug: string;
	title: string;
	sections: Section[];
}

export interface Section {
	id: string;
	title: string;
	span: number;
	/** One column of short rows instead of the grid; omitted = grid (ADR 0010). */
	layout?: SectionLayout;
	cards: Card[];
}

export type SectionLayout = 'grid' | 'list';
/** `tile` is for link cards, `stat` for integration cards that allow it (ADR 0017). */
export type CardVariant = 'compact' | 'tile' | 'stat';

export interface Card {
	id: string;
	type: string;
	w: number;
	h: number;
	/** How the card looks; omitted = compact (ADR 0010). */
	variant?: CardVariant;
	options: unknown;
}

export interface LinkOptions {
	label: string;
	url: string;
	icon?: string;
	newTab?: boolean;
	/** Show whether the URL is reachable (checked by the server, M1d). */
	status?: boolean;
	/** Skip TLS certificate verification for that check. */
	insecureTls?: boolean;
}

/** One validation problem reported by the server (path + stable code). */
export interface Problem {
	path: string;
	code: string;
}
