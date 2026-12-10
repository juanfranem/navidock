import { PICTURE_VERSION } from '#lib/theme/picture.js';

/** Translation keys of the errors the upload can end with. */
export type BackgroundError =
	| 'background.error.tooLarge'
	| 'background.error.type'
	| 'background.error.pixels'
	| 'background.error.generic';

export type BackgroundResult<T> = ({ ok: true } & T) | { ok: false; error: BackgroundError };

const GENERIC: BackgroundError = 'background.error.generic';
const BY_STATUS: Record<number, BackgroundError> = {
	413: 'background.error.tooLarge',
	415: 'background.error.type',
	422: 'background.error.pixels'
};

/**
 * PUT /api/background with the file as the raw body (ADR 0091). The server
 * checks the bytes, not the type or name. Never throws.
 */
export async function uploadBackground(
	file: Blob,
	fetcher: typeof fetch = fetch
): Promise<BackgroundResult<{ version: string }>> {
	try {
		const res = await fetcher('/api/background', { method: 'PUT', body: file });
		if (!res.ok) return { ok: false, error: BY_STATUS[res.status] ?? GENERIC };
		const body = (await res.json()) as { version?: string };
		if (!body.version || !PICTURE_VERSION.test(body.version)) return { ok: false, error: GENERIC };
		return { ok: true, version: body.version };
	} catch {
		return { ok: false, error: GENERIC };
	}
}

/** DELETE /api/background. Never throws. */
export async function deleteBackground(
	fetcher: typeof fetch = fetch
): Promise<BackgroundResult<object>> {
	try {
		const res = await fetcher('/api/background', { method: 'DELETE' });
		return res.ok ? { ok: true } : { ok: false, error: GENERIC };
	} catch {
		return { ok: false, error: GENERIC };
	}
}
