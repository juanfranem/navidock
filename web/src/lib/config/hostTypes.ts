/** The card types the host renders itself, with no integration behind them (ADR 0058). */
export const HOST_TYPES = [
	'link',
	'clock',
	'countdown',
	'embed',
	'note',
	'bookmarks',
	'search'
] as const;

export const isHostType = (type: string): boolean =>
	(HOST_TYPES as readonly string[]).includes(type);
