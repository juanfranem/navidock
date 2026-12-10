import { describe, expect, it, vi } from 'vitest';
import { getConfig, putConfig } from './config';
import type { ConfigDocument } from '#lib/config/types.js';

const doc: ConfigDocument = { version: 1, boards: [] };
const raw = '{\n  "version": 1,\n  "boards": []\n}\n';

function reply(status: number, body: string, headers: Record<string, string> = {}) {
	return vi.fn(() => Promise.resolve(new Response(body, { status, headers })));
}

describe('getConfig', () => {
	it('returns the document, raw body and etag', async () => {
		const f = reply(200, raw, { ETag: '"abc"' });
		expect(await getConfig(f)).toEqual({
			ok: true,
			doc,
			raw,
			etag: '"abc"',
			redacted: false
		});
		expect(f).toHaveBeenCalledWith('/api/config', expect.objectContaining({ cache: 'no-store' }));
	});

	it('flags the guest copy (ADR 0049)', async () => {
		const f = reply(200, raw, { ETag: '"guest-1"', 'X-NaviDock-Redacted': '1' });
		expect(await getConfig(f)).toMatchObject({ ok: true, etag: '"guest-1"', redacted: true });
	});

	it.each([
		['0123456789abcdef', '0123456789abcdef'],
		['0123456789ABCDEF', undefined],
		['abc");', undefined]
	])('keeps the picture version only when well formed (%s)', async (header, want) => {
		const f = reply(200, raw, { ETag: '"a"', 'X-NaviDock-Background': header });
		expect(await getConfig(f)).toMatchObject({ ok: true, background: want });
	});

	it('has no picture without the header', async () => {
		const res = await getConfig(reply(200, raw, { ETag: '"a"' }));
		expect(res).toMatchObject({ ok: true, background: undefined });
	});

	it('reports http errors', async () => {
		expect(await getConfig(reply(500, '{"error":"internal"}'))).toEqual({
			ok: false,
			error: { kind: 'http', status: 500 }
		});
	});

	it('maps 401 to unauthenticated', async () => {
		expect(await getConfig(reply(401, '{"error":"unauthenticated"}'))).toEqual({
			ok: false,
			error: { kind: 'unauthenticated' }
		});
	});

	it('reports network errors', async () => {
		const f = vi.fn(() => Promise.reject(new Error('offline')));
		expect(await getConfig(f)).toEqual({ ok: false, error: { kind: 'http', status: 0 } });
	});
});

describe('putConfig', () => {
	it('sends JSON with If-Match and returns the stored document', async () => {
		const f = reply(200, raw, { ETag: '"new"' });
		expect(await putConfig(doc, '"old"', f)).toEqual({
			ok: true,
			doc,
			raw,
			etag: '"new"',
			redacted: false
		});
		expect(f).toHaveBeenCalledWith(
			'/api/config',
			expect.objectContaining({
				method: 'PUT',
				body: JSON.stringify(doc),
				headers: { 'Content-Type': 'application/json', 'If-Match': '"old"' }
			})
		);
	});

	it('maps 412 to stale', async () => {
		expect(await putConfig(doc, '"old"', reply(412, '{"error":"stale"}'))).toEqual({
			ok: false,
			error: { kind: 'stale' }
		});
	});

	it('maps 422 to invalid with code and details', async () => {
		const body =
			'{"error":"invalid_config","details":[{"path":"boards[0].slug","code":"invalid_format"}]}';
		expect(await putConfig(doc, '"e"', reply(422, body))).toEqual({
			ok: false,
			error: {
				kind: 'invalid',
				code: 'invalid_config',
				details: [{ path: 'boards[0].slug', code: 'invalid_format' }]
			}
		});
	});

	it('maps 422 without details', async () => {
		expect(await putConfig(doc, '"e"', reply(422, '{"error":"unsupported_version"}'))).toEqual({
			ok: false,
			error: { kind: 'invalid', code: 'unsupported_version', details: [] }
		});
	});

	it('maps 413 to a too_large problem', async () => {
		expect(await putConfig(doc, '"e"', reply(413, '{"error":"too_large"}'))).toEqual({
			ok: false,
			error: { kind: 'invalid', code: 'too_large', details: [] }
		});
	});

	it('maps 401 to unauthenticated', async () => {
		expect(await putConfig(doc, '"e"', reply(401, '{"error":"unauthenticated"}'))).toEqual({
			ok: false,
			error: { kind: 'unauthenticated' }
		});
	});

	it('maps other statuses to http', async () => {
		expect(await putConfig(doc, '"e"', reply(403, '{"error":"cross_origin"}'))).toEqual({
			ok: false,
			error: { kind: 'http', status: 403 }
		});
	});
});
