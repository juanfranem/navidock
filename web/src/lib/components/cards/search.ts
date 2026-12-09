import {
	DEFAULT_SEARCH_ENGINE,
	SEARCH_ENGINES,
	SEARCH_SLOT,
	type SearchEngineId
} from '#lib/config/searchEngines.js';
import { searchUrlProblem } from '#lib/config/validate.js';
import type { SearchOptions } from '#lib/config/types.js';

export { SEARCH_ENGINES };

/** The address of the card's engine with the %s slot still in it, or null when a custom one is unusable. */
export function engineTemplate(o: SearchOptions): string | null {
	const engine = o.engine ?? DEFAULT_SEARCH_ENGINE;
	if (engine === 'custom') return searchUrlProblem(o.url ?? '') ? null : (o.url ?? null);
	return Object.hasOwn(SEARCH_ENGINES, engine) ? SEARCH_ENGINES[engine as SearchEngineId] : null;
}

/**
 * The address to open for the typed text: the engine's template with the one
 * %s slot replaced by the percent-encoded text. The slot is validated to be in
 * the path or query, so the host and scheme are always the template's.
 * Returns null when the card has no usable address.
 */
export function buildSearchUrl(o: SearchOptions, text: string): string | null {
	const template = engineTemplate(o);
	if (template === null) return null;
	// A function replacer: the encoded text must never be read as "$&" and friends.
	return template.replace(SEARCH_SLOT, () => encodeURIComponent(text));
}
