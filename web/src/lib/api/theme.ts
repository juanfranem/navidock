import type { Theme } from '#lib/theme/tokens.js';

/** Why an import failed; each has a translated message (theme.import.error.*). */
export type ImportError =
	'invalid_url' | 'fetch_failed' | 'too_large' | 'invalid_theme' | 'unauthenticated';

export type ImportResult = { ok: true; theme: Theme } | { ok: false; error: ImportError };

const KNOWN: readonly string[] = [
	'invalid_url',
	'fetch_failed',
	'too_large',
	'invalid_theme',
	'unauthenticated'
];

/**
 * POST /api/theme/import: the server downloads the theme file once and
 * returns it validated (M2d, ADR 0011). Never throws; anything unexpected,
 * network errors included, is fetch_failed.
 */
export async function importTheme(
	url: string,
	fetcher: typeof fetch = fetch
): Promise<ImportResult> {
	try {
		const res = await fetcher('/api/theme/import', {
			method: 'POST',
			body: JSON.stringify({ url }),
			headers: { 'Content-Type': 'application/json' }
		});
		const body = (await res.json()) as { theme?: Theme; error?: string };
		if (res.ok && body.theme) return { ok: true, theme: body.theme };
		const error = KNOWN.includes(body.error ?? '') ? (body.error as ImportError) : 'fetch_failed';
		return { ok: false, error };
	} catch {
		return { ok: false, error: 'fetch_failed' };
	}
}
