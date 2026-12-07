import { describe, expect, it, vi } from 'vitest';
import { importTheme } from './theme.js';

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

describe('importTheme', () => {
	it('posts the address and returns the theme', async () => {
		const theme = { mode: 'dark', light: { accent: '#ff0000' } };
		const fetcher = vi.fn().mockResolvedValue(json({ theme }));
		expect(await importTheme('https://example.test/t.json', fetcher)).toEqual({ ok: true, theme });
		const [path, init] = fetcher.mock.calls[0] as [string, RequestInit];
		expect(path).toBe('/api/theme/import');
		expect(init.method).toBe('POST');
		expect(init.body).toBe('{"url":"https://example.test/t.json"}');
	});

	it.each([
		['invalid_url', 400, 'invalid_url'],
		['fetch_failed', 502, 'fetch_failed'],
		['too_large', 502, 'too_large'],
		['invalid_theme', 422, 'invalid_theme'],
		['unauthenticated', 401, 'unauthenticated'],
		['something new', 500, 'fetch_failed']
	])('maps %s', async (code, status, want) => {
		const fetcher = vi.fn().mockResolvedValue(json({ error: code }, status));
		expect(await importTheme('x', fetcher)).toEqual({ ok: false, error: want });
	});

	it('never throws', async () => {
		expect(await importTheme('x', vi.fn().mockRejectedValue(new Error('offline')))).toEqual({
			ok: false,
			error: 'fetch_failed'
		});
		expect(await importTheme('x', vi.fn().mockResolvedValue(new Response('<html>')))).toEqual({
			ok: false,
			error: 'fetch_failed'
		});
	});
});
