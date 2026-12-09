/**
 * The fixed engines of the search card (M11c, ADR 0061 Q1): id → address with
 * one %s slot for the typed text. The server knows the ids only
 * (config.SearchEngines in Go); a shared test table keeps the lists equal.
 * Every address is https, and the slot is in the query, never in the host.
 */
export const SEARCH_ENGINES = {
	duckduckgo: 'https://duckduckgo.com/?q=%s',
	google: 'https://www.google.com/search?q=%s',
	bing: 'https://www.bing.com/search?q=%s',
	brave: 'https://search.brave.com/search?q=%s',
	startpage: 'https://www.startpage.com/sp/search?query=%s',
	kagi: 'https://kagi.com/search?q=%s',
	qwant: 'https://www.qwant.com/?q=%s',
	ecosia: 'https://www.ecosia.org/search?q=%s'
} as const;

export type SearchEngineId = keyof typeof SEARCH_ENGINES;

/** Proper nouns, so they are not translated. */
export const SEARCH_ENGINE_NAMES: Record<SearchEngineId, string> = {
	duckduckgo: 'DuckDuckGo',
	google: 'Google',
	bing: 'Bing',
	brave: 'Brave Search',
	startpage: 'Startpage',
	kagi: 'Kagi',
	qwant: 'Qwant',
	ecosia: 'Ecosia'
};

/** The engine a card uses when none is set. */
export const DEFAULT_SEARCH_ENGINE: SearchEngineId = 'duckduckgo';

/** The slot of an address that the typed text fills. */
export const SEARCH_SLOT = '%s';
