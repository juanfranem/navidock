import type { Manifest } from '#lib/api/integrations.js';

function own(texts: Record<string, string> | undefined, key: string): string | undefined {
	return texts && Object.hasOwn(texts, key) ? texts[key] : undefined;
}

/**
 * A manifest text (labels, help, choices) in `locale`, then English, then the
 * key itself. Plain text: callers render it as text, never as HTML (ADR 0015).
 */
export function integrationText(
	manifest: Manifest | undefined,
	key: string,
	locale: string
): string {
	const i18n = manifest?.i18n ?? {};
	const texts = (loc: string) => (Object.hasOwn(i18n, loc) ? i18n[loc] : undefined);
	return own(texts(locale), key) ?? own(texts('en'), key) ?? key;
}
