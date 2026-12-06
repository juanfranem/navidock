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
		expect(e.failure).toEqual({ kind: 'invalid', problems });
		await e.save();
		expect(e.failure).toEqual({ kind: 'invalid', problems: [{ path: '', code: 'invalid_json' }] });
		await e.save();
		expect(e.failure).toEqual({ kind: 'http', status: 500 });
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
});
