import { PICTURE_VERSION } from '#lib/theme/picture.js';
import type { ConfigDocument, Problem } from '#lib/config/types.js';

export type ApiError =
	| { kind: 'stale' }
	| { kind: 'unauthenticated' }
	| { kind: 'invalid'; code: string; details: Problem[] }
	| { kind: 'http'; status: number };

/**
 * raw is the exact response body, used for export without re-serialising.
 * redacted: the server sent the guest copy (no connection URLs or private
 * card options, ADR 0049); it must never be edited, saved or exported.
 */
export type ConfigResult =
	| {
			ok: true;
			doc: ConfigDocument;
			raw: string;
			etag: string;
			redacted: boolean;
			background?: string;
	  }
	| { ok: false; error: ApiError };

async function toResult(res: Response): Promise<ConfigResult> {
	if (res.ok) {
		const raw = await res.text();
		const picture = res.headers.get('X-NaviDock-Background') ?? '';
		return {
			ok: true,
			doc: JSON.parse(raw) as ConfigDocument,
			raw,
			etag: res.headers.get('ETag') ?? '',
			redacted: res.headers.get('X-NaviDock-Redacted') === '1',
			// The picture's version, announced by the server (ADR 0091); checked again before use.
			background: PICTURE_VERSION.test(picture) ? picture : undefined
		};
	}
	if (res.status === 401) return { ok: false, error: { kind: 'unauthenticated' } };
	if (res.status === 412) return { ok: false, error: { kind: 'stale' } };
	// Too large as sent or once stored: a problem the editor can explain.
	if (res.status === 413)
		return { ok: false, error: { kind: 'invalid', code: 'too_large', details: [] } };
	if (res.status === 422) {
		const body = (await res.json()) as { error?: string; details?: Problem[] };
		return {
			ok: false,
			error: { kind: 'invalid', code: body.error ?? '', details: body.details ?? [] }
		};
	}
	return { ok: false, error: { kind: 'http', status: res.status } };
}

/** GET /api/config. Never throws: network failures are status 0. */
export async function getConfig(fetcher: typeof fetch = fetch): Promise<ConfigResult> {
	try {
		return await toResult(await fetcher('/api/config', { cache: 'no-store' }));
	} catch {
		return { ok: false, error: { kind: 'http', status: 0 } };
	}
}

/** PUT /api/config with optimistic concurrency (If-Match). Never throws. */
export async function putConfig(
	doc: ConfigDocument,
	etag: string,
	fetcher: typeof fetch = fetch
): Promise<ConfigResult> {
	try {
		const res = await fetcher('/api/config', {
			method: 'PUT',
			body: JSON.stringify(doc),
			headers: { 'Content-Type': 'application/json', 'If-Match': etag }
		});
		return await toResult(res);
	} catch {
		return { ok: false, error: { kind: 'http', status: 0 } };
	}
}
