import { afterEach, describe, expect, it, vi } from 'vitest';
import { configState } from '#lib/config/state.svelte.js';
import type { ConfigDocument } from '#lib/config/types.js';
import { Editor } from './editor.svelte.js';

const doc: ConfigDocument = {
	version: 1,
	boards: [{ id: 'b1', slug: 'home', title: 'Home', sections: [] }]
};

function reply(status: number, body: unknown, etag = '') {
	return new Response(typeof body === 'string' ? body : JSON.stringify(body), {
		status,
		headers: etag ? { ETag: etag } : {}
	});
}

afterEach(() => vi.unstubAllGlobals());

describe('Editor', () => {
	it('is dirty only while the draft differs from the original', () => {
		const e = new Editor(doc, '"v1"');
		expect(e.dirty).toBe(false);
		e.apply((d) => {
			d.boards[0].title = 'Casa';
		});
		expect(e.dirty).toBe(true);
		e.apply((d) => {
			d.boards[0].title = 'Home';
		});
		expect(e.dirty).toBe(false);
		expect(doc.boards[0].title).toBe('Home'); // the original is never touched
	});

	it('saves with the ETag the draft was based on and hands the result to configState', async () => {
		const fetch = vi.fn().mockResolvedValue(reply(200, doc, '"v2"'));
		vi.stubGlobal('fetch', fetch);
		const e = new Editor(doc, '"v1"');
		expect(await e.save()).toBe(true);
		expect((fetch.mock.calls[0][1] as RequestInit).headers).toMatchObject({ 'If-Match': '"v1"' });
		expect(configState.etag).toBe('"v2"');
		expect(e.failure).toBeNull();
	});

	it('maps 412, 422 and other errors', async () => {
		const problems = [{ path: 'boards[0].slug', code: 'duplicate' }];
		vi.stubGlobal(
			'fetch',
			vi
				.fn()
				.mockResolvedValueOnce(reply(412, ''))
				.mockResolvedValueOnce(reply(422, { error: 'invalid_config', details: problems }))
				.mockResolvedValueOnce(reply(422, { error: 'invalid_json' }))
				.mockResolvedValueOnce(reply(500, ''))
		);
		const e = new Editor(doc, '"v1"');
		await e.save();
		expect(e.failure).toEqual({ kind: 'stale' });
		await e.save();
		expect(e.failure).toMatchObject({ kind: 'invalid', problems });
		await e.save();
		expect(e.failure).toMatchObject({
			kind: 'invalid',
			problems: [{ path: '', code: 'invalid_json' }]
		});
		await e.save();
		expect(e.failure).toEqual({ kind: 'http', status: 500 });
	});

	it('maps 401 to unauthenticated and keeps the draft', async () => {
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(reply(401, { error: 'unauthenticated' })));
		const e = new Editor(doc, '"v1"');
		e.apply((d) => {
			d.boards[0].title = 'Casa';
		});
		expect(await e.save()).toBe(false);
		expect(e.failure).toEqual({ kind: 'unauthenticated' });
		expect(e.draft.boards[0].title).toBe('Casa');
		expect(e.dirty).toBe(true);
	});

	it('overwrite maps a 401 while re-reading to unauthenticated', async () => {
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(reply(401, { error: 'unauthenticated' })));
		const e = new Editor(doc, '"v1"');
		expect(await e.overwrite()).toBe(false);
		expect(e.failure).toEqual({ kind: 'unauthenticated' });
	});

	it('keeps the document a 422 refers to, even after later edits', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn().mockResolvedValue(
				reply(422, {
					error: 'invalid_config',
					details: [{ path: 'boards[0].title', code: 'required' }]
				})
			)
		);
		const e = new Editor(doc, '"v1"');
		await e.save();
		e.apply((d) => {
			d.boards.unshift({ id: 'b0', slug: 'new', title: 'New', sections: [] });
		});
		expect(e.failure?.kind === 'invalid' && e.failure.sent.boards.map((b) => b.id)).toEqual(['b1']);
	});

	it('overwrite never saves over the guest copy (ADR 0049)', async () => {
		const fetch = vi.fn().mockResolvedValue(
			new Response(JSON.stringify(doc), {
				status: 200,
				headers: { ETag: '"guest-1"', 'X-NaviDock-Redacted': '1' }
			})
		);
		vi.stubGlobal('fetch', fetch);
		const e = new Editor(doc, '"v1"');
		expect(await e.overwrite()).toBe(false);
		expect(e.failure).toEqual({ kind: 'unauthenticated' });
		expect(fetch).toHaveBeenCalledTimes(1); // no PUT
	});

	it('overwrite re-reads the ETag and saves over it', async () => {
		const fetch = vi
			.fn()
			.mockResolvedValueOnce(reply(200, doc, '"v9"'))
			.mockResolvedValueOnce(reply(200, doc, '"v10"'));
		vi.stubGlobal('fetch', fetch);
		const e = new Editor(doc, '"v1"');
		expect(await e.overwrite()).toBe(true);
		expect((fetch.mock.calls[1][1] as RequestInit).headers).toMatchObject({ 'If-Match': '"v9"' });
	});

	describe('pending secrets', () => {
		const withConns: ConfigDocument = {
			...doc,
			connections: [
				{ id: 'k1', integration: 'jellyfin', name: 'Media', options: { url: 'https://jf.lan' } },
				{ id: 'k2', integration: 'jellyfin', name: 'Other', options: { url: 'https://o.lan' } }
			]
		};

		it('are kept apart from the draft and make it dirty', () => {
			const e = new Editor(withConns, '"v1"');
			e.setSecret('k1', {
				kind: 'set',
				value: 'S3CRET',
				bound: { integration: 'demo', origin: 'https://a.lan', insecureTls: false }
			});
			expect(e.dirty).toBe(true);
			expect(e.pendingSecret('k1')).toEqual({
				kind: 'set',
				value: 'S3CRET',
				bound: { integration: 'demo', origin: 'https://a.lan', insecureTls: false }
			});
			expect(JSON.stringify(e.draft)).not.toContain('S3CRET');
			e.setSecret('k1', null);
			expect(e.dirty).toBe(false);
		});

		it('are sent after the document, in order, and cleared', async () => {
			const fetch = vi
				.fn()
				.mockResolvedValueOnce(reply(200, withConns, '"v2"'))
				.mockResolvedValueOnce(reply(200, { set: true, matches: true, updatedAt: 'now' }))
				.mockResolvedValueOnce(new Response(null, { status: 204 }));
			vi.stubGlobal('fetch', fetch);
			const e = new Editor(withConns, '"v1"');
			e.setSecret('k1', {
				kind: 'set',
				value: 'S3CRET',
				bound: { integration: 'demo', origin: 'https://a.lan', insecureTls: false }
			});
			e.setSecret('k2', { kind: 'remove' });
			expect(await e.save()).toBe(true);
			const calls = fetch.mock.calls.map(([url, init]) => `${(init as RequestInit).method} ${url}`);
			expect(calls).toEqual([
				'PUT /api/config',
				'PUT /api/connections/k1/secret',
				'DELETE /api/connections/k2/secret'
			]);
			expect((fetch.mock.calls[0][1] as RequestInit).body as string).not.toContain('S3CRET');
			expect((fetch.mock.calls[1][1] as RequestInit).body).toBe('{"value":"S3CRET"}');
			expect(e.dirty).toBe(false);
			expect(e.pendingSecret('k1')).toBeUndefined();
		});

		it('a failed secret keeps the document saved and the change pending', async () => {
			const fetch = vi
				.fn()
				.mockResolvedValueOnce(reply(200, withConns, '"v2"'))
				.mockResolvedValueOnce(reply(422, { error: 'no_secret' }))
				.mockResolvedValueOnce(reply(200, withConns, '"v3"'))
				.mockResolvedValueOnce(reply(200, { set: true, matches: true, updatedAt: 'now' }));
			vi.stubGlobal('fetch', fetch);
			const e = new Editor(withConns, '"v1"');
			e.setSecret('k1', {
				kind: 'set',
				value: 'S3CRET',
				bound: { integration: 'demo', origin: 'https://a.lan', insecureTls: false }
			});
			expect(await e.save()).toBe(false);
			expect(e.failure).toMatchObject({ kind: 'secret', connection: 'k1' });
			expect(configState.etag).toBe('"v2"');
			expect(e.pendingSecret('k1')).toEqual({
				kind: 'set',
				value: 'S3CRET',
				bound: { integration: 'demo', origin: 'https://a.lan', insecureTls: false }
			});
			expect(e.dirty).toBe(true);
			// Retrying saves over the new ETag, then the secret.
			expect(await e.save()).toBe(true);
			expect((fetch.mock.calls[2][1] as RequestInit).headers).toMatchObject({ 'If-Match': '"v2"' });
			expect(e.failure).toBeNull();
		});

		it('drop the changes of a deleted connection', async () => {
			const fetch = vi.fn().mockResolvedValueOnce(reply(200, doc, '"v2"'));
			vi.stubGlobal('fetch', fetch);
			const e = new Editor(withConns, '"v1"');
			e.setSecret('k1', {
				kind: 'set',
				value: 'S3CRET',
				bound: { integration: 'demo', origin: 'https://a.lan', insecureTls: false }
			});
			e.apply((d) => {
				d.connections = [];
			});
			expect(await e.save()).toBe(true);
			expect(fetch).toHaveBeenCalledTimes(1);
			expect(e.pendingSecret('k1')).toBeUndefined();
		});
	});
});
