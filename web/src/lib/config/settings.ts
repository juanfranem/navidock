import type { ConfigDocument, Settings } from './types.js';

/**
 * Sets one dashboard setting in doc, leaving the others alone. An undefined
 * value removes the key, and an empty settings object is removed too, so
 * default settings stay out of the stored file (as on the Go side).
 */
export function setSetting<K extends keyof Settings>(
	doc: ConfigDocument,
	key: K,
	value: Settings[K] | undefined
): void {
	const settings: Settings = { ...doc.settings };
	if (value === undefined) delete settings[key];
	else settings[key] = value;
	if (Object.keys(settings).length) doc.settings = settings;
	else delete doc.settings;
}
