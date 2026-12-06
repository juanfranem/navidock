import { describe, expect, it } from 'vitest';
import { fetchHealth } from './health';

const respond = (status: number, body: unknown) => () =>
	Promise.resolve(new Response(JSON.stringify(body), { status }));

describe('fetchHealth', () => {
	it('returns the backend version when healthy', async () => {
		const got = await fetchHealth(respond(200, { status: 'ok', version: '1.2.3' }));
		expect(got).toEqual({ ok: true, version: '1.2.3' });
	});

	it('is not ok on a non-200 answer', async () => {
		expect(await fetchHealth(respond(503, {}))).toEqual({ ok: false });
	});

	it('is not ok on an unexpected body', async () => {
		expect(await fetchHealth(respond(200, { status: 'down' }))).toEqual({ ok: false });
	});

	it('is not ok when the request fails', async () => {
		expect(await fetchHealth(() => Promise.reject(new Error('offline')))).toEqual({ ok: false });
	});
});
