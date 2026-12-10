import { describe, expect, it, vi } from 'vitest';
import { deleteBackground, MAX_BACKGROUND_BYTES, uploadBackground } from './background';

const file = new Blob(['x'], { type: 'image/png' });
const reply = (status: number, body = '') =>
	vi.fn(() => Promise.resolve(new Response(body, { status })));

describe('uploadBackground', () => {
	it('sends the raw file with PUT and returns the version', async () => {
		const f = reply(200, '{"version":"0123456789abcdef"}');
		expect(await uploadBackground(file, f)).toEqual({ ok: true, version: '0123456789abcdef' });
		expect(f).toHaveBeenCalledWith('/api/background', { method: 'PUT', body: file });
	});

	it.each([
		[413, 'background.error.tooLarge'],
		[415, 'background.error.type'],
		[422, 'background.error.pixels'],
		[500, 'background.error.generic'],
		[401, 'background.error.generic']
	])('maps %i to %s', async (status, error) => {
		expect(await uploadBackground(file, reply(status, '{}'))).toEqual({ ok: false, error });
	});

	it('refuses a file over 5 MiB without sending it', async () => {
		// The server answers 413 and closes before a big body is sent, so the
		// browser's fetch fails and could only show the generic error.
		const f = reply(200, '{"version":"0123456789abcdef"}');
		const big = new Blob([new Uint8Array(MAX_BACKGROUND_BYTES + 1)]);
		expect(await uploadBackground(big, f)).toEqual({
			ok: false,
			error: 'background.error.tooLarge'
		});
		expect(f).not.toHaveBeenCalled();
		const limit = new Blob([new Uint8Array(MAX_BACKGROUND_BYTES)]);
		expect(await uploadBackground(limit, f)).toMatchObject({ ok: true });
	});

	it('rejects a bad version in a 200', async () => {
		expect(await uploadBackground(file, reply(200, '{"version":"x"}'))).toEqual({
			ok: false,
			error: 'background.error.generic'
		});
	});

	it('never throws', async () => {
		const f = vi.fn(() => Promise.reject(new Error('offline')));
		expect(await uploadBackground(file, f)).toEqual({
			ok: false,
			error: 'background.error.generic'
		});
	});
});

describe('deleteBackground', () => {
	it('is ok on 204', async () => {
		const f = vi.fn(() => Promise.resolve(new Response(null, { status: 204 })));
		expect(await deleteBackground(f)).toEqual({ ok: true });
		expect(f).toHaveBeenCalledWith('/api/background', { method: 'DELETE' });
	});
	it('reports failures without throwing', async () => {
		expect(await deleteBackground(reply(500))).toEqual({
			ok: false,
			error: 'background.error.generic'
		});
		const f = vi.fn(() => Promise.reject(new Error('offline')));
		expect(await deleteBackground(f)).toEqual({ ok: false, error: 'background.error.generic' });
	});
});
