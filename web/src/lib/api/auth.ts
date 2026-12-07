import type { Problem } from '#lib/config/types.js';

/** Why an auth call failed (server codes from ADR 0012 / M3b1). */
export type AuthError =
	| { kind: 'invalid_credentials' }
	| { kind: 'too_many_attempts'; retryAfter: number }
	| { kind: 'login_disabled' }
	| { kind: 'last_user' }
	| { kind: 'unknown_user' }
	| { kind: 'not_configured' }
	| { kind: 'unauthenticated' }
	| { kind: 'forbidden' }
	/** 503; sso: the sign-in provider, not NaviDock, cannot answer. */
	| { kind: 'busy'; sso?: true }
	| { kind: 'invalid'; details: Problem[] }
	| { kind: 'network' }
	| { kind: 'http'; status: number };

export type AuthResult<T = void> =
	(T extends void ? { ok: true } : { ok: true; value: T }) | { ok: false; error: AuthError };

export type AuthSettings = { enabled: boolean; guestView: boolean; hasUsers: boolean };

export type AuthSettingsUpdate = {
	enabled: boolean;
	guestView: boolean;
	admin?: { username: string; password: string };
};

async function toError(res: Response): Promise<AuthError> {
	let body: { error?: string; details?: Problem[] } = {};
	try {
		body = (await res.json()) as typeof body;
	} catch {
		// not JSON: fall back to the status
	}
	switch (res.status) {
		case 401:
			return body.error === 'invalid_credentials'
				? { kind: 'invalid_credentials' }
				: { kind: 'unauthenticated' };
		case 403:
			return { kind: 'forbidden' };
		case 404:
			if (body.error === 'unknown_user') return { kind: 'unknown_user' };
			if (body.error === 'sso_not_configured') return { kind: 'not_configured' };
			break;
		case 409:
			return body.error === 'last_user' ? { kind: 'last_user' } : { kind: 'login_disabled' };
		case 422:
			return { kind: 'invalid', details: body.details ?? [] };
		case 429:
			return {
				kind: 'too_many_attempts',
				retryAfter: Number(res.headers.get('Retry-After')) || 60
			};
		case 503:
			return body.error === 'sso_unavailable' ? { kind: 'busy', sso: true } : { kind: 'busy' };
	}
	return { kind: 'http', status: res.status };
}

async function call(
	fetcher: typeof fetch,
	path: string,
	method: string,
	body?: unknown
): Promise<{ ok: true; res: Response } | { ok: false; error: AuthError }> {
	let res: Response;
	try {
		res = await fetcher(path, {
			method,
			cache: 'no-store',
			...(body === undefined
				? {}
				: { body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } })
		});
	} catch {
		return { ok: false, error: { kind: 'network' } };
	}
	return res.ok ? { ok: true, res } : { ok: false, error: await toError(res) };
}

async function noContent(
	p: ReturnType<typeof call>
): Promise<{ ok: true } | { ok: false; error: AuthError }> {
	const r = await p;
	return r.ok ? { ok: true } : r;
}

async function settings(
	p: ReturnType<typeof call>
): Promise<{ ok: true; value: AuthSettings } | { ok: false; error: AuthError }> {
	const r = await p;
	if (!r.ok) return r;
	try {
		const b = (await r.res.json()) as Partial<AuthSettings>;
		return {
			ok: true,
			value: {
				enabled: b.enabled === true,
				guestView: b.guestView === true,
				hasUsers: b.hasUsers === true
			}
		};
	} catch {
		return { ok: false, error: { kind: 'http', status: r.res.status } };
	}
}

/** POST /api/auth/login; the session cookie is set by the server. */
export function login(username: string, password: string, fetcher: typeof fetch = fetch) {
	return noContent(call(fetcher, '/api/auth/login', 'POST', { username, password }));
}

/** POST /api/auth/logout. */
export function logout(fetcher: typeof fetch = fetch) {
	return noContent(call(fetcher, '/api/auth/logout', 'POST'));
}

/** GET /api/auth/settings (needs a signed-in user while login is on). */
export function getAuthSettings(fetcher: typeof fetch = fetch) {
	return settings(call(fetcher, '/api/auth/settings', 'GET'));
}

/** PUT /api/auth/settings; turning login on signs the caller in. */
export function putAuthSettings(update: AuthSettingsUpdate, fetcher: typeof fetch = fetch) {
	return settings(call(fetcher, '/api/auth/settings', 'PUT', update));
}

/** PUT /api/auth/users/{name}/password: the signed-in user's own password. */
export function changePassword(
	name: string,
	current: string,
	next: string,
	fetcher: typeof fetch = fetch
) {
	return noContent(
		call(fetcher, `${userPath(name)}/password`, 'PUT', {
			current,
			new: next
		})
	);
}

function userPath(name: string): string {
	return `/api/auth/users/${encodeURIComponent(name)}`;
}

/** A user in "Users & login"; linked: has a single sign-on link (M3e). */
export type UserEntry = { name: string; linked: boolean };

/** GET /api/auth/users: the users, in file order (M3c). */
export async function listUsers(
	fetcher: typeof fetch = fetch
): Promise<{ ok: true; value: UserEntry[] } | { ok: false; error: AuthError }> {
	const r = await call(fetcher, '/api/auth/users', 'GET');
	if (!r.ok) return r;
	try {
		const b = (await r.res.json()) as { users?: { name?: unknown; linked?: unknown }[] };
		const users = (b.users ?? []).flatMap((u) =>
			typeof u.name === 'string' ? [{ name: u.name, linked: u.linked === true }] : []
		);
		return { ok: true, value: users };
	} catch {
		return { ok: false, error: { kind: 'http', status: r.res.status } };
	}
}

/** POST /api/auth/users; the value is the stored (lower-case) name. */
export async function addUser(
	username: string,
	password: string,
	fetcher: typeof fetch = fetch
): Promise<{ ok: true; value: string } | { ok: false; error: AuthError }> {
	const r = await call(fetcher, '/api/auth/users', 'POST', { username, password });
	if (!r.ok) return r;
	try {
		const b = (await r.res.json()) as { name?: unknown };
		return { ok: true, value: typeof b.name === 'string' ? b.name : username.toLowerCase() };
	} catch {
		return { ok: true, value: username.toLowerCase() };
	}
}

/** DELETE /api/auth/users/{name}; ends that user's sessions. */
export function deleteUser(name: string, fetcher: typeof fetch = fetch) {
	return noContent(call(fetcher, userPath(name), 'DELETE'));
}

/** DELETE /api/auth/users/{name}/oidc: removes a user's single sign-on link. */
export function unlinkUserSSO(name: string, fetcher: typeof fetch = fetch) {
	return noContent(call(fetcher, `${userPath(name)}/oidc`, 'DELETE'));
}

/** PUT /api/auth/users/{name}/password for another user: no current password. */
export function resetPassword(name: string, next: string, fetcher: typeof fetch = fetch) {
	return noContent(call(fetcher, `${userPath(name)}/password`, 'PUT', { new: next }));
}

/**
 * The "Sign in with …" link (M3e): a plain link, so it works without
 * JavaScript navigation; the server keeps `next` and checks it again.
 */
export function ssoLoginURL(next: string | null | undefined): string {
	return `/api/auth/oidc/login?next=${encodeURIComponent(safeReturnPath(next))}`;
}

/**
 * POST /api/auth/oidc/link with the current password (#51): the provider URL
 * to send the browser to.
 */
export async function linkSSO(
	password: string,
	fetcher: typeof fetch = fetch
): Promise<{ ok: true; value: string } | { ok: false; error: AuthError }> {
	const r = await call(fetcher, '/api/auth/oidc/link', 'POST', { password });
	if (!r.ok) return r;
	try {
		const b = (await r.res.json()) as { url?: unknown };
		if (typeof b.url === 'string') return { ok: true, value: b.url };
	} catch {
		// fall through
	}
	return { ok: false, error: { kind: 'http', status: r.res.status } };
}

/** DELETE /api/auth/oidc/link. */
export function unlinkSSO(fetcher: typeof fetch = fetch) {
	return noContent(call(fetcher, '/api/auth/oidc/link', 'DELETE'));
}

const base = 'http://navidock.invalid';

/**
 * The page to return to after signing in: only a path on this site, never
 * another site and never the login page itself, so the login page cannot be
 * used as an open redirect. The value is parsed the way the browser will
 * parse it (which drops tabs and newlines and treats a backslash as `/`) and
 * rebuilt from the parsed path, rather than matched as text.
 */
export function safeReturnPath(next: string | null | undefined): string {
	// eslint-disable-next-line no-control-regex -- control characters are exactly what is refused
	if (!next || !next.startsWith('/') || /[\u0000-\u001f\u007f\\]/.test(next)) return '/';
	let url: URL;
	try {
		url = new URL(next, base);
	} catch {
		return '/';
	}
	if (url.origin !== base) return '/';
	if (url.pathname === '/login' || url.pathname.startsWith('/login/')) return '/';
	// Dot segments can collapse into `//host` (`/.//x`), which the browser
	// would read as another site.
	const path = url.pathname + url.search + url.hash;
	return path.startsWith('//') ? '/' : path;
}
