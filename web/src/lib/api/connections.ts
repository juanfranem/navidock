// Clients for the connection secret and test routes (M4d2, ADR 0023). A
// secret value is only ever sent in a request body; it is never returned,
// logged or kept here.
import type { Connection, Problem } from '#lib/config/types.js';

/** What may be known about a connection's saved secret: never its value. */
export type SecretStatus =
	| { set: false }
	/** matches: false when it was saved for another address or integration. */
	| {
			set: true;
			matches: boolean;
			updatedAt: string;
			/** A saved address secret that starts with http:// (ADR 0063); never its host. */
			plainHttp?: boolean;
	  };

export type ConnectionError =
	| { kind: 'unknown_connection' }
	| { kind: 'unauthenticated' }
	/** 422: invalid_secret, no_secret, invalid_config or not_testable. */
	| { kind: 'invalid'; code: string; details: Problem[] }
	| { kind: 'http'; status: number };

export type Result<T> = { ok: true; value: T } | { ok: false; error: ConnectionError };

/** The answer of a connection test: works, or the stable error code. */
export type TestResult =
	{ ok: true } | { ok: false; code: string; status?: number; permission?: string };

function isObject(v: unknown): v is Record<string, unknown> {
	return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function path(id: string, what: 'secret' | 'test') {
	return `/api/connections/${encodeURIComponent(id)}/${what}`;
}

async function toError(res: Response): Promise<ConnectionError> {
	let body: unknown = null;
	try {
		body = await res.json();
	} catch {
		// not JSON: fall back to the status
	}
	const code = isObject(body) && typeof body.error === 'string' ? body.error : '';
	if (res.status === 401) return { kind: 'unauthenticated' };
	if (res.status === 404 && code === 'unknown_connection') return { kind: 'unknown_connection' };
	if (res.status === 422) {
		const details =
			isObject(body) && Array.isArray(body.details) ? (body.details as Problem[]) : [];
		return { kind: 'invalid', code, details };
	}
	return { kind: 'http', status: res.status };
}

async function request(
	fetcher: typeof fetch,
	url: string,
	method: string,
	body?: unknown
): Promise<{ ok: true; res: Response } | { ok: false; error: ConnectionError }> {
	let res: Response;
	try {
		res = await fetcher(url, {
			method,
			cache: 'no-store',
			...(body === undefined
				? {}
				: { body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } })
		});
	} catch {
		return { ok: false, error: { kind: 'http', status: 0 } };
	}
	return res.ok ? { ok: true, res } : { ok: false, error: await toError(res) };
}

function parseStatus(v: unknown): SecretStatus | null {
	if (!isObject(v)) return null;
	if (v.set === false) return { set: false };
	if (v.set !== true) return null;
	return {
		set: true,
		matches: v.matches === true,
		updatedAt: typeof v.updatedAt === 'string' ? v.updatedAt : '',
		...(v.plainHttp === true ? { plainHttp: true } : {})
	};
}

async function status(r: Awaited<ReturnType<typeof request>>): Promise<Result<SecretStatus>> {
	if (!r.ok) return r;
	try {
		const s = parseStatus(await r.res.json());
		if (s) return { ok: true, value: s };
	} catch {
		// fall through
	}
	return { ok: false, error: { kind: 'http', status: r.res.status } };
}

/** GET …/secret. Never throws. */
export async function getSecretStatus(
	id: string,
	fetcher: typeof fetch = fetch
): Promise<Result<SecretStatus>> {
	return status(await request(fetcher, path(id, 'secret'), 'GET'));
}

/** PUT …/secret with the new value; the status it leaves. Never throws. */
export async function putSecret(
	id: string,
	value: string,
	fetcher: typeof fetch = fetch
): Promise<Result<SecretStatus>> {
	return status(await request(fetcher, path(id, 'secret'), 'PUT', { value }));
}

/** DELETE …/secret. Never throws. */
export async function deleteSecret(
	id: string,
	fetcher: typeof fetch = fetch
): Promise<Result<null>> {
	const r = await request(fetcher, path(id, 'secret'), 'DELETE');
	return r.ok ? { ok: true, value: null } : r;
}

/**
 * POST …/test with a draft connection and, when typed, its secret; without
 * one the server uses the saved secret if it still matches. Never throws.
 */
export async function testConnection(
	draft: Connection,
	secret?: string,
	fetcher: typeof fetch = fetch
): Promise<Result<TestResult>> {
	const { id, ...connection } = draft;
	const body = secret === undefined ? { connection } : { connection, secret };
	const r = await request(fetcher, path(id, 'test'), 'POST', body);
	if (!r.ok) return r;
	try {
		const b: unknown = await r.res.json();
		if (isObject(b) && b.ok === true) return { ok: true, value: { ok: true } };
		if (isObject(b) && b.ok === false && isObject(b.error) && typeof b.error.code === 'string') {
			const value: TestResult = { ok: false, code: b.error.code };
			if (typeof b.error.status === 'number') value.status = b.error.status;
			if (typeof b.error.permission === 'string') value.permission = b.error.permission;
			return { ok: true, value };
		}
	} catch {
		// fall through
	}
	return { ok: false, error: { kind: 'http', status: r.res.status } };
}
