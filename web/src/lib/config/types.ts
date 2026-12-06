// Mirrors the config document schema v4 (docs/adr/0004, 0009). Kept by hand: the
// document is small and the Go side is the source of truth for validation.
import type { Theme } from '#lib/theme/tokens.js';

export interface ConfigDocument {
	version: number;
	settings?: Settings;
	boards: Board[];
}

export interface Settings {
	/** Show a letter instead of loading icon images from other sites. */
	blockRemoteIcons?: boolean;
	/** Colour scheme and colour overrides (M2a, ADR 0009). */
	theme?: Theme;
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
	cards: Card[];
}

export interface Card {
	id: string;
	type: string;
	w: number;
	h: number;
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
