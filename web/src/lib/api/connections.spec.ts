import { afterEach, describe, expect, it, vi } from 'vitest';
import { deleteSecret, getSecretStatus, putSecret, testConnection } from './connections.js';

function reply(status: number, body?: unknown) {
	return vi.fn<typeof fetch>(() =>
		Promise.resolve(
			body === undefined ? new Response(null, { status }) : Response.json(body, { status })
		)
	);
}

const SECRET = 'k-s3cret-value';

afterEach(() => vi.restoreAllMocks());

describe('secret status', () => {
	it('parses the saved and unsaved states', async () => {
		const f = reply(200, { set: false });
		expect(await getSecretStatus('k1', f)).toEqual({ ok: true, value: { set: false } });
		expect(f).toHaveBeenCalledWith(
			'/api/connections/k1/secret',
			expect.objectContaining({ method: 'GET', cache: 'no-store' })
		);
		expect(
			await getSecretStatus(
				'k1',
				reply(200, { set: true, matches: false, updatedAt: '2026-12-07T10:00:00Z' })
			)
		).toEqual({
			ok: true,
			value: { set: true, matches: false, updatedAt: '2026-12-07T10:00:00Z' }
		});
	});

	it('maps errors', async () => {
		expect(await getSecretStatus('x', reply(404, { error: 'unknown_connection' }))).toEqual({
			ok: false,
			error: { kind: 'unknown_connection' }
		});
		expect(await getSecretStatus('x', reply(401, { error: 'unauthenticated' }))).toEqual({
			ok: false,
			error: { kind: 'unauthenticated' }
		});
		expect(await getSecretStatus('x', reply(200, { nope: 1 }))).toEqual({
			ok: false,
			error: { kind: 'http', status: 200 }
		});
		const down = vi.fn<typeof fetch>(() => Promise.reject(new Error('offline')));
		expect(await getSecretStatus('x', down)).toEqual({
			ok: false,
			error: { kind: 'http', status: 0 }
		});
	});
});

describe('saving and removing a secret', () => {
	it('sends the value only in the PUT body', async () => {
		const log = vi.spyOn(console, 'log');
		const err = vi.spyOn(console, 'error');
		const f = reply(200, { set: true, matches: true, updatedAt: 'now' });
		expect(await putSecret('k 1', SECRET, f)).toEqual({
			ok: true,
			value: { set: true, matches: true, updatedAt: 'now' }
		});
		const [url, init] = f.mock.calls[0];
		expect(url).toBe('/api/connections/k%201/secret');
		expect(url as string).not.toContain(SECRET);
		expect(init).toMatchObject({ method: 'PUT', body: JSON.stringify({ value: SECRET }) });
		expect(log).not.toHaveBeenCalled();
		expect(err).not.toHaveBeenCalled();
	});

	it('reports a refused value with its problem', async () => {
		const f = reply(422, {
			error: 'invalid_secret',
			details: [{ path: 'value', code: 'too_long' }]
		});
		expect(await putSecret('k1', 'x', f)).toEqual({
			ok: false,
			error: {
				kind: 'invalid',
				code: 'invalid_secret',
				details: [{ path: 'value', code: 'too_long' }]
			}
		});
	});

	it('deletes', async () => {
		const f = reply(204);
		expect(await deleteSecret('k1', f)).toEqual({ ok: true, value: null });
		expect(f).toHaveBeenCalledWith(
			'/api/connections/k1/secret',
			expect.objectContaining({ method: 'DELETE' })
		);
	});
});

describe('testing a connection', () => {
	const draft = {
		id: 'n1',
		integration: 'jellyfin',
		name: 'Media',
		options: { url: 'https://jf.lan' }
	};

	it('posts the draft without its id, and the typed secret', async () => {
		const f = reply(200, { ok: true });
		expect(await testConnection(draft, SECRET, f)).toEqual({ ok: true, value: { ok: true } });
		const [url, init] = f.mock.calls[0];
		expect(url).toBe('/api/connections/n1/test');
		expect(JSON.parse(init?.body as string)).toEqual({
			connection: { integration: 'jellyfin', name: 'Media', options: { url: 'https://jf.lan' } },
			secret: SECRET
		});
	});

	it('leaves the secret out to use the saved one', async () => {
		const f = reply(200, { ok: false, error: { code: 'upstream_unauthorized', status: 401 } });
		expect(await testConnection(draft, undefined, f)).toEqual({
			ok: true,
			value: { ok: false, code: 'upstream_unauthorized', status: 401 }
		});
		expect(JSON.parse(f.mock.calls[0][1]?.body as string)).not.toHaveProperty('secret');
	});

	it('keeps the permission a test says is missing', async () => {
		const f = reply(200, {
			ok: false,
			error: { code: 'missing_permission', permission: 'INFO:READ_ANY' }
		});
		expect(await testConnection(draft, undefined, f)).toEqual({
			ok: true,
			value: { ok: false, code: 'missing_permission', permission: 'INFO:READ_ANY' }
		});
	});

	it('maps a refused draft', async () => {
		const f = reply(422, {
			error: 'invalid_config',
			details: [{ path: 'connection.options.url', code: 'required' }]
		});
		expect(await testConnection(draft, undefined, f)).toEqual({
			ok: false,
			error: {
				kind: 'invalid',
				code: 'invalid_config',
				details: [{ path: 'connection.options.url', code: 'required' }]
			}
		});
	});
});
