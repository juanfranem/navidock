// Mirrors the config document schema v13 (docs/adr/0004, 0009, 0010, 0011, 0023, 0057, 0058, 0061). Kept by hand: the
// document is small and the Go side is the source of truth for validation.
import type { SearchEngineId } from './searchEngines.js';
import type { GlyphId } from '#lib/icons/glyphs.js';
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
	/** The "Allow actions" switch (ADR 0073); only where the integration offers it. */
	allowActions?: boolean;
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
	/** A built-in glyph drawn before the title (ADR 0089); omitted = none. */
	icon?: GlyphId;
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

/** Options of a "clock" card (M11a, ADR 0058). */
export interface ClockOptions {
	/** IANA name; empty or absent = the viewer's own zone. */
	timeZone?: string;
	/** Absent = "auto", the language's habit. */
	hour?: 'auto' | '12' | '24';
	/** Absent = true. */
	showDate?: boolean;
	showSeconds?: boolean;
	label?: string;
	/** World clocks (M20c): up to 6 cities, instead of timeZone. */
	zones?: ClockZone[];
}

/** One city of a world clock. */
export interface ClockZone {
	timeZone: string;
	label?: string;
}

/** Options of a "countdown" card (M20c): the time left until a date. */
export interface CountdownOptions {
	title?: string;
	/** "YYYY-MM-DDTHH:MM", read in timeZone. */
	target: string;
	/** IANA name; empty or absent = the viewer's own zone. */
	timeZone?: string;
}

/** Options of an "embed" card (M20d, ADR 0084): another page in a sandboxed iframe. */
export interface EmbedOptions {
	title?: string;
	/** Absolute http(s) address of the page. */
	url: string;
	/** Guests may see the card; default false. */
	public?: boolean;
}

/** Options of a "note" card (M11a, ADR 0058): plain text. */
export interface NoteOptions {
	title?: string;
	text: string;
}

/** One link of a "bookmarks" card: the url and icon rules of the link card. */
export interface Bookmark {
	label: string;
	url: string;
	icon?: string;
}

/** Options of a "bookmarks" card (M11b, ADR 0058): 1 to 20 links. */
export interface BookmarksOptions {
	title?: string;
	links: Bookmark[];
}

/** Options of a "search" card (M11c, ADR 0058): the browser opens the engine with the typed text. */
export interface SearchOptions {
	/** Absent = "duckduckgo". */
	engine?: SearchEngineId | 'custom';
	/** The address of a custom engine, with one %s slot (only with engine "custom"). */
	url?: string;
	/** Absent = true. */
	newTab?: boolean;
	placeholder?: string;
}

/** One validation problem reported by the server (path + stable code). */
export interface Problem {
	path: string;
	code: string;
}
