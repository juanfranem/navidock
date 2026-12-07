import { describe, expect, it, vi } from 'vitest';
import {
	addUser,
	changePassword,
	deleteUser,
	getAuthSettings,
	login,
	logout,
	linkSSO,
	listUsers,
	unlinkUserSSO,
	putAuthSettings,
	resetPassword,
	safeReturnPath,
	ssoLoginURL,
	unlinkSSO
} from './auth';

function reply(status: number, body = '', headers: Record<string, string> = {}) {
	return vi.fn(() => Promise.resolve(new Response(body || null, { status, headers })));
}
const offline = () => vi.fn(() => Promise.reject(new Error('offline')));

describe('login', () => {
	it('posts JSON and succeeds on 204', async () => {
		const f = reply(204);
		expect(await login('ana', 'pw', f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/login',
			expect.objectContaining({
				method: 'POST',
				body: '{"username":"ana","password":"pw"}',
				headers: { 'Content-Type': 'application/json' }
			})
		);
	});

	it('maps errors', async () => {
		expect(await login('a', 'b', reply(401, '{"error":"invalid_credentials"}'))).toEqual({
			ok: false,
			error: { kind: 'invalid_credentials' }
		});
		expect(
			await login('a', 'b', reply(429, '{"error":"too_many_attempts"}', { 'Retry-After': '900' }))
		).toEqual({ ok: false, error: { kind: 'too_many_attempts', retryAfter: 900 } });
		expect(await login('a', 'b', reply(409, '{"error":"login_disabled"}'))).toEqual({
			ok: false,
			error: { kind: 'login_disabled' }
		});
		expect(await login('a', 'b', offline())).toEqual({ ok: false, error: { kind: 'network' } });
		expect(await login('a', 'b', reply(500))).toEqual({
			ok: false,
			error: { kind: 'http', status: 500 }
		});
	});
});

describe('logout', () => {
	it('posts to logout', async () => {
		const f = reply(204);
		expect(await logout(f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith('/api/auth/logout', expect.objectContaining({ method: 'POST' }));
	});
});

describe('auth settings', () => {
	it('reads settings', async () => {
		const f = reply(200, '{"enabled":true,"guestView":false,"hasUsers":true}');
		expect(await getAuthSettings(f)).toEqual({
			ok: true,
			value: { enabled: true, guestView: false, hasUsers: true }
		});
		expect(await getAuthSettings(reply(401, '{"error":"unauthenticated"}'))).toEqual({
			ok: false,
			error: { kind: 'unauthenticated' }
		});
	});

	it('puts settings and maps field errors', async () => {
		const f = reply(200, '{"enabled":true,"guestView":true,"hasUsers":true}');
		const body = { enabled: true, guestView: true, admin: { username: 'ana', password: 'pw' } };
		expect(await putAuthSettings(body, f)).toEqual({
			ok: true,
			value: { enabled: true, guestView: true, hasUsers: true }
		});
		expect(f).toHaveBeenCalledWith(
			'/api/auth/settings',
			expect.objectContaining({ method: 'PUT', body: JSON.stringify(body) })
		);
		const bad = reply(
			422,
			'{"error":"invalid_settings","details":[{"path":"admin.username","code":"invalid_username"}]}'
		);
		expect(await putAuthSettings(body, bad)).toEqual({
			ok: false,
			error: { kind: 'invalid', details: [{ path: 'admin.username', code: 'invalid_username' }] }
		});
	});
});

describe('changePassword', () => {
	it('puts to the user path', async () => {
		const f = reply(204);
		expect(await changePassword('ana.b', 'old', 'new', f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/users/ana.b/password',
			expect.objectContaining({ method: 'PUT', body: '{"current":"old","new":"new"}' })
		);
	});
});

describe('safeReturnPath', () => {
	it.each([
		['/', '/'],
		['/b/home', '/b/home'],
		['/b/home?x=1#y', '/b/home?x=1#y'],
		['//evil.example', '/'],
		['/\\evil.example', '/'],
		['https://evil.example', '/'],
		['javascript:alert(1)', '/'],
		['b/home', '/'],
		['', '/'],
		[null, '/'],
		['/login', '/'],
		['/login?next=/x', '/'],
		['/\t/evil.example', '/'],
		['/\n/evil.example', '/'],
		['/\r\\evil.example', '/'],
		[decodeURIComponent('%2F%09%2Fevil.example'), '/'],
		['/%2F/evil.example', '/%2F/evil.example'],
		['/./b/home', '/b/home'],
		['/.//evil.example', '/'],
		['/x/..//evil.example', '/'],
		['/b/..//evil.example?x#y', '/']
	])('%s → %s', (input, want) => {
		expect(safeReturnPath(input)).toBe(want);
	});
});

describe('users', () => {
	it('lists users', async () => {
		const f = reply(200, '{"users":[{"name":"admin","linked":true},{"name":"bob"},{"x":1}]}');
		expect(await listUsers(f)).toEqual({
			ok: true,
			value: [
				{ name: 'admin', linked: true },
				{ name: 'bob', linked: false }
			]
		});
		expect(f).toHaveBeenCalledWith('/api/auth/users', expect.objectContaining({ method: 'GET' }));
		expect(await listUsers(reply(200, 'nope'))).toEqual({
			ok: false,
			error: { kind: 'http', status: 200 }
		});
		expect(await listUsers(reply(409, '{"error":"login_disabled"}'))).toEqual({
			ok: false,
			error: { kind: 'login_disabled' }
		});
	});

	it("removes another user's single sign-on link", async () => {
		const f = reply(204, '');
		expect(await unlinkUserSSO('Bob Two', f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/users/Bob%20Two/oidc',
			expect.objectContaining({ method: 'DELETE' })
		);
		expect(await unlinkUserSSO('x', reply(404, '{"error":"unknown_user"}'))).toEqual({
			ok: false,
			error: { kind: 'unknown_user' }
		});
	});

	it('adds a user and returns the stored name', async () => {
		const f = reply(201, '{"name":"bob"}');
		expect(await addUser('Bob', 'password2', f)).toEqual({ ok: true, value: 'bob' });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/users',
			expect.objectContaining({
				method: 'POST',
				body: '{"username":"Bob","password":"password2"}'
			})
		);
		const details = [{ path: 'username', code: 'username_taken' }];
		expect(
			await addUser(
				'bob',
				'password2',
				reply(422, JSON.stringify({ error: 'invalid_user', details }))
			)
		).toEqual({ ok: false, error: { kind: 'invalid', details } });
	});

	it('deletes a user', async () => {
		const f = reply(204);
		expect(await deleteUser('a/b', f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/users/a%2Fb',
			expect.objectContaining({ method: 'DELETE' })
		);
		expect(await deleteUser('admin', reply(409, '{"error":"last_user"}'))).toEqual({
			ok: false,
			error: { kind: 'last_user' }
		});
		expect(await deleteUser('ghost', reply(404, '{"error":"unknown_user"}'))).toEqual({
			ok: false,
			error: { kind: 'unknown_user' }
		});
		expect(await deleteUser('ghost', reply(404))).toEqual({
			ok: false,
			error: { kind: 'http', status: 404 }
		});
	});

	it("resets another user's password without the current one", async () => {
		const f = reply(204);
		expect(await resetPassword('bob', 'password3', f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/users/bob/password',
			expect.objectContaining({ method: 'PUT', body: '{"new":"password3"}' })
		);
	});
});

describe('single sign-on', () => {
	it('builds the sign-in link from a safe return path', () => {
		expect(ssoLoginURL('/b/lab?x=1')).toBe('/api/auth/oidc/login?next=%2Fb%2Flab%3Fx%3D1');
		expect(ssoLoginURL('//evil.example')).toBe('/api/auth/oidc/login?next=%2F');
		expect(ssoLoginURL(null)).toBe('/api/auth/oidc/login?next=%2F');
	});

	it('starts linking and returns the provider URL', async () => {
		const f = reply(200, '{"url":"https://idp.example/authorize?x=1"}');
		expect(await linkSSO('pw-1', f)).toEqual({
			ok: true,
			value: 'https://idp.example/authorize?x=1'
		});
		expect(f).toHaveBeenCalledWith(
			'/api/auth/oidc/link',
			expect.objectContaining({ method: 'POST', body: '{"password":"pw-1"}' })
		);
		expect(await linkSSO('pw-1', reply(401, '{"error":"invalid_credentials"}'))).toEqual({
			ok: false,
			error: { kind: 'invalid_credentials' }
		});
		expect(await linkSSO('pw-1', reply(200, '{}'))).toEqual({
			ok: false,
			error: { kind: 'http', status: 200 }
		});
		expect(await linkSSO('pw-1', reply(401, '{"error":"unauthenticated"}'))).toEqual({
			ok: false,
			error: { kind: 'unauthenticated' }
		});
		expect(await linkSSO('pw-1', reply(404, '{"error":"sso_not_configured"}'))).toEqual({
			ok: false,
			error: { kind: 'not_configured' }
		});
	});

	it('unlinks', async () => {
		const f = reply(204);
		expect(await unlinkSSO(f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/oidc/link',
			expect.objectContaining({ method: 'DELETE' })
		);
		expect(await unlinkSSO(reply(401, '{"error":"unauthenticated"}'))).toEqual({
			ok: false,
			error: { kind: 'unauthenticated' }
		});
		expect(await unlinkSSO(reply(404, '{"error":"sso_not_configured"}'))).toEqual({
			ok: false,
			error: { kind: 'not_configured' }
		});
	});
});
