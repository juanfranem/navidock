import { afterEach, describe, expect, it, vi } from 'vitest';
import { startLink, unlink } from './sso.js';

function answer(status: number, body?: unknown) {
	vi.stubGlobal(
		'fetch',
		vi.fn(() =>
			Promise.resolve(
				body === undefined ? new Response(null, { status }) : Response.json(body, { status })
			)
		)
	);
}

afterEach(() => vi.unstubAllGlobals());

describe('startLink', () => {
	it('sends the browser to the provider', async () => {
		answer(200, { url: 'https://idp.example/authorize?x=1' });
		const go = vi.fn();
		expect(await startLink('pw-1', go)).toBeNull();
		expect(go).toHaveBeenCalledWith('https://idp.example/authorize?x=1');
	});

	it('tells a wrong password apart', async () => {
		answer(401, { error: 'invalid_credentials' });
		const go = vi.fn();
		expect(await startLink('nope', go)).toBe('wrong_password');
		expect(go).not.toHaveBeenCalled();
	});

	it.each([
		[503, { error: 'sso_unavailable' }, 'auth.ssoUnavailable'],
		[503, { error: 'busy' }, 'auth.busy'],
		[401, { error: 'unauthenticated' }, 'errors.unauthenticated'],
		[500, { error: 'internal' }, 'auth.error']
	])('%i explains why', async (status, body, key) => {
		answer(status, body);
		const go = vi.fn();
		expect(await startLink('pw-1', go)).toEqual({ key });
		expect(go).not.toHaveBeenCalled();
	});
});

describe('unlink', () => {
	it('is quiet on success and explains a failure', async () => {
		answer(204);
		expect(await unlink()).toBeNull();
		answer(401, { error: 'unauthenticated' });
		expect(await unlink()).toEqual({ key: 'errors.unauthenticated' });
	});
});
