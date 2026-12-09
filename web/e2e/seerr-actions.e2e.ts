import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext } from '@playwright/test';
import { allowAllActions, expect, seed, SCHEMA_VERSION, test } from './helpers';

// Approving and declining Seerr requests (M17d, ADR 0073), against the real
// server and a local fake Seerr this file starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const USER = 'admin';
const PASSWORD = 'password1';
const KEY = '0123456789abcdef0123456789abcdef';

const TITLES: Record<number, { id: number; tmdb: number; title: string }> = {
	31: { id: 31, tmdb: 1001, title: 'The Lighthouse Keepers' },
	30: { id: 30, tmdb: 1002, title: 'Salt and Static' }
};

let seerr: http.Server;
let base: string;
let pending: number[] = [];
/** Every write the fake received: method, path and API key header. */
let writes: { method: string; path: string; key: string | undefined }[] = [];

function reset() {
	pending = [31, 30];
	writes = [];
}

test.beforeAll(async () => {
	seerr = http.createServer((req, res) => {
		res.writeHead(200, { 'Content-Type': 'application/json' });
		const url = req.url ?? '';
		const write = /^\/api\/v1\/request\/(\d+)\/(approve|decline)$/.exec(url);
		if (req.method === 'POST' && write) {
			writes.push({ method: req.method, path: url, key: req.headers['x-api-key'] as string });
			pending = pending.filter((id) => id !== Number(write[1]));
			res.end('{}');
			return;
		}
		if (url.startsWith('/api/v1/request?')) {
			res.end(
				JSON.stringify({
					results: pending.map((id) => ({
						id,
						status: 1,
						type: 'movie',
						createdAt: '2026-03-03T07:15:00.000Z',
						media: { mediaType: 'movie', tmdbId: TITLES[id].tmdb }
					}))
				})
			);
			return;
		}
		const movie = /^\/api\/v1\/movie\/(\d+)$/.exec(url);
		const known = Object.values(TITLES).find((t) => movie && t.tmdb === Number(movie[1]));
		if (known) {
			res.end(JSON.stringify({ title: known.title, releaseDate: '2019-01-01' }));
			return;
		}
		res.writeHead(404);
		res.end('{}');
	});
	await new Promise<void>((resolve) => seerr.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(seerr.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => seerr.close(() => resolve()));
});

async function setLogin(request: APIRequestContext, enabled: boolean) {
	const body = enabled
		? { enabled, guestView: false, admin: { username: USER, password: PASSWORD } }
		: { enabled, guestView: false };
	let res = await request.put('/api/auth/settings', { data: body });
	if (res.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		res = await request.put('/api/auth/settings', {
			data: enabled ? { enabled, guestView: false } : body
		});
	}
	if (!res.ok()) throw new Error(`setting login failed: ${res.status()}`);
	if (enabled && wantActions) await allowAllActions(request);
}

test.afterEach(async ({ request }) => {
	await setLogin(request, false);
});

/** A board with the Seerr recent card; the switch is as asked. */
// Turning login on switches every "Allow actions" off (#165): setLogin puts them back.
let wantActions = false;

async function seedBoard(request: APIRequestContext, allowActions: boolean) {
	wantActions = allowActions;
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{
					id: 'cSeerr',
					integration: 'seerr',
					name: 'Requests',
					...(allowActions ? { allowActions: true } : {}),
					options: { url: base }
				}
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sReq',
							title: 'Requests',
							span: 2,
							cards: [
								{
									id: 'rRecent',
									type: 'seerr.recent',
									w: 2,
									h: 3,
									options: { connection: 'cSeerr', filter: 'pending', limit: 5 }
								}
							]
						}
					]
				}
			]
		})
	);
	const put = await request.put('/api/connections/cSeerr/secret', { data: { value: KEY } });
	expect(put.ok()).toBe(true);
}

async function signIn(page: import('@playwright/test').Page) {
	await setLogin(page.request, true);
	const login = await page.request.post('/api/auth/login', {
		data: { username: USER, password: PASSWORD }
	});
	expect(login.ok()).toBe(true);
}

test('approving acts at once, declining asks first, each sends one request', async ({
	page,
	request
}) => {
	reset();
	await seedBoard(request, true);
	await signIn(page);
	await page.goto('/');

	const rows = page.locator('[data-testid="list-action"]');
	await expect(rows).toHaveText(['Approve', 'Decline', 'Approve', 'Decline']);

	// Declining opens the shared confirmation; cancelling sends nothing.
	await page.getByRole('button', { name: 'Decline Salt and Static' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toContainText('Decline the request for Salt and Static?');
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toHaveCount(0);
	expect(writes).toEqual([]);

	// Confirming sends exactly one decline for that request.
	await page.getByRole('button', { name: 'Decline Salt and Static' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Decline', exact: true }).click();
	await expect.poll(() => writes.length).toBe(1);
	expect(writes[0]).toEqual({ method: 'POST', path: '/api/v1/request/30/decline', key: KEY });
	await expect(page.getByText('Salt and Static')).toHaveCount(0);

	// Approving needs no confirmation.
	const approve = page.getByRole('button', { name: 'Approve The Lighthouse Keepers' });
	await expect(approve).toHaveAttribute('aria-disabled', 'false', { timeout: 3000 });
	await approve.click();
	await expect.poll(() => writes.length).toBe(2);
	expect(writes[1]).toEqual({ method: 'POST', path: '/api/v1/request/31/approve', key: KEY });
	await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('with the connection switch off there are no controls and nothing is sent', async ({
	page,
	request
}) => {
	reset();
	await seedBoard(request, false);
	await signIn(page);
	await page.goto('/');
	await expect(page.getByText('Salt and Static')).toHaveCount(1);
	await expect(page.getByRole('button', { name: /Approve|Decline/ })).toHaveCount(0);

	const res = await page.request.post('/api/cards/rRecent/action', {
		data: { target: '31', action: 'approve' }
	});
	expect(res.status()).toBe(403);
	expect(await res.json()).toEqual({ error: 'actions_disabled' });
	expect(writes).toEqual([]);
});

test('with login off there are no controls and the route refuses', async ({ page, request }) => {
	reset();
	await seedBoard(request, true);
	await setLogin(request, false);
	await page.goto('/');
	await expect(page.getByText('Salt and Static')).toHaveCount(1);
	await expect(page.getByRole('button', { name: /Approve|Decline/ })).toHaveCount(0);

	const res = await page.request.post('/api/cards/rRecent/action', {
		data: { target: '31', action: 'decline' }
	});
	expect(res.status()).toBe(403);
	expect(await res.json()).toEqual({ error: 'login_required' });
	expect(writes).toEqual([]);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the buttons and the question follow the language', async ({ page, request }) => {
		reset();
		await seedBoard(request, true);
		await signIn(page);
		await page.goto('/');
		await expect(page.locator('[data-testid="list-action"]').first()).toHaveText('Aprobar');
		await page
			.getByRole('button', { name: /^Rechazar / })
			.first()
			.click();
		await expect(page.getByRole('dialog')).toContainText('¿Rechazar la petición de');
		expect(writes).toEqual([]);
	});
});
