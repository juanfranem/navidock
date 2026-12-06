// Tiny in-house i18n (see docs/adr/0002-in-house-i18n.md).
import { derived, writable } from 'svelte/store';
import en from './en.json';
import es from './es.json';

type Dictionary = Record<string, string>;
type Params = Record<string, string | number>;

export const dictionaries = { en, es } satisfies Record<string, Dictionary>;
export type Locale = keyof typeof dictionaries;
export type MessageKey = keyof typeof en;

const fallback: Locale = 'en';

function isLocale(value: string): value is Locale {
	return Object.hasOwn(dictionaries, value);
}

/** Picks the first supported locale from the browser's preferred languages. */
export function detectLocale(languages: readonly string[]): Locale {
	for (const tag of languages) {
		const base = tag.toLowerCase().split('-')[0];
		if (isLocale(base)) return base;
	}
	return fallback;
}

/** Looks up `key` in `loc`, then in English, then returns the key itself. */
export function translate(
	loc: Locale,
	key: string,
	params?: Params,
	dicts: Record<Locale, Dictionary> = dictionaries
): string {
	const message = dicts[loc][key] ?? dicts[fallback][key] ?? key;
	if (!params) return message;
	return message.replace(/\{(\w+)\}/g, (match, name: string) =>
		name in params ? String(params[name]) : match
	);
}

export const locale = writable<Locale>(fallback);

export const t = derived(
	locale,
	(loc) =>
		(key: MessageKey, params?: Params): string =>
			translate(loc, key, params)
);
