import { describe, expect, it, vi } from 'vitest';
import { getSession } from './session';

function reply(status: number, body: string) {
	return vi.fn(() => Promise.resolve(new Response(body, { status })));
}

const off = { enabled: false, user: null };

describe('getSession', () => {
	it('parses the session', async () => {
		const f = reply(200, '{"enabled":true,"user":{"name":"ana"}}');
		expect(await getSession(f)).toEqual({ enabled: true, user: { name: 'ana' } });
		expect(f).toHaveBeenCalledWith(
			'/api/auth/session',
			expect.objectContaining({ cache: 'no-store' })
		);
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
