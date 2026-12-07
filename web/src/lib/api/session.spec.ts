import { describe, expect, it, vi } from 'vitest';
import { getSession } from './session';

function reply(status: number, body: string) {
	return vi.fn(() => Promise.resolve(new Response(body, { status })));
}

const off = { enabled: false, guestView: false, user: null, sso: null };

describe('getSession', () => {
	it('parses the session', async () => {
		const f = reply(200, '{"enabled":true,"guestView":true,"user":{"name":"ana"}}');
		expect(await getSession(f)).toEqual({
			enabled: true,
			guestView: true,
			user: { name: 'ana', source: 'session', linked: false },
			sso: null
		});
		expect(f).toHaveBeenCalledWith(
			'/api/auth/session',
			expect.objectContaining({ cache: 'no-store' })
		);
	});

	it('reads the user source', async () => {
		const f = reply(200, '{"enabled":true,"user":{"name":"ana@x","source":"proxy"}}');
		expect((await getSession(f)).user).toEqual({ name: 'ana@x', source: 'proxy', linked: false });
	});

	it('reads a missing guestView as false', async () => {
		expect(await getSession(reply(200, '{"enabled":true,"user":null}'))).toEqual({
			enabled: true,
			guestView: false,
			user: null,
			sso: null
		});
	});

	it('parses login off', async () => {
		expect(await getSession(reply(200, '{"enabled":false,"user":null}'))).toEqual(off);
	});

	it('treats network failures as login off', async () => {
		const f = vi.fn(() => Promise.reject(new Error('offline')));
		expect(await getSession(f)).toEqual(off);
	});

	it('treats http errors and bad bodies as login off', async () => {
		expect(await getSession(reply(500, '{"error":"internal"}'))).toEqual(off);
		expect(await getSession(reply(200, 'not json'))).toEqual(off);
		expect(await getSession(reply(200, '{"enabled":"yes"}'))).toEqual(off);
	});
});

describe('single sign-on in the session', () => {
	it('reads the provider name and the link', async () => {
		const f = reply(
			200,
			'{"enabled":true,"user":{"name":"ana","source":"session","linked":true},"sso":{"name":"Authentik"}}'
		);
		expect(await getSession(f)).toEqual({
			enabled: true,
			guestView: false,
			user: { name: 'ana', source: 'session', linked: true },
			sso: { name: 'Authentik' }
		});
	});

	it('ignores a malformed sso', async () => {
		for (const sso of ['"x"', '{}', '{"name":3}', 'null']) {
			const f = reply(200, `{"enabled":true,"user":null,"sso":${sso}}`);
			expect((await getSession(f)).sso).toBeNull();
		}
	});
});
