import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext } from '@playwright/test';
import { allowAllActions, expect, seed, SCHEMA_VERSION, test } from './helpers';

// Pausing and resuming DNS blocking (M17c, ADR 0073), against the real server
// and a local fake Pi-hole v6 this file starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const USER = 'admin';
const PASSWORD = 'password1';

let pihole: http.Server;
let base: string;
let blocking = 'enabled';
/** Every write the fake received: method, path and JSON body. */
let writes: { method: string; path: string; body: unknown }[] = [];

function reset() {
	blocking = 'enabled';
	writes = [];
}

test.beforeAll(async () => {
	pihole = http.createServer((req, res) => {
		const chunks: Buffer[] = [];
		req.on('data', (c: Buffer) => chunks.push(c));
		req.on('end', () => {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			if (req.method === 'POST' && req.url === '/api/dns/blocking') {
				const body = JSON.parse(Buffer.concat(chunks).toString() || 'null') as {
					blocking: boolean;
					timer: number | null;
				};
				writes.push({ method: req.method, path: req.url, body });
				blocking = body.blocking ? 'enabled' : 'disabled';
				res.end(JSON.stringify({ blocking, timer: body.timer }));
				return;
			}
			if (req.url === '/api/stats/summary') {
				res.end(JSON.stringify({ queries: { total: 1000, blocked: 250, percent_blocked: 25 } }));
				return;
			}
			if (req.url === '/api/dns/blocking') {
				res.end(JSON.stringify({ blocking, timer: null }));
				return;
			}
			res.writeHead(404);
			res.end('{}');
		});
	});
	await new Promise<void>((resolve) => pihole.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(pihole.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => pihole.close(() => resolve()));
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

/** A board with the Pi-hole blocked and summary cards; the switch is as asked. */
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
					id: 'cPi',
					integration: 'pihole',
					name: 'Pi',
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
							id: 'sDns',
							title: 'DNS',
							span: 2,
							cards: [
								{
									id: 'dBlocked',
									type: 'pihole.blocked',
									w: 2,
									h: 3,
									options: { connection: 'cPi' }
								},
								{
									id: 'dSummary',
									type: 'pihole.summary',
									w: 2,
									h: 3,
									options: { connection: 'cPi' }
								}
							]
						}
					]
				}
			]
		})
	);
}

async function signIn(page: import('@playwright/test').Page) {
	await setLogin(page.request, true);
	const login = await page.request.post('/api/auth/login', {
		data: { username: USER, password: PASSWORD }
	});
	expect(login.ok()).toBe(true);
}

test('a signed-in user pauses and resumes blocking, the summary card has no buttons', async ({
	page,
	request
}) => {
	reset();
	await seedBoard(request, true);
	await signIn(page);
	await page.goto('/');

	const view = page.locator('[data-view="gauge"]').first();
	await expect(view.getByTestId('gauge')).toHaveCount(1);
	await expect(view.getByTestId('gauge-action')).toHaveText([
		'Pause 5 min',
		'Pause 30 min',
		'Pause until resumed',
		'Resume blocking'
	]);
	await expect(page.locator('[data-view="counts"]').getByRole('button')).toHaveCount(0);

	// Pausing needs no confirmation and sends exactly one request.
	await view.getByRole('button', { name: 'Pause 5 min' }).click();
	await expect.poll(() => writes.length).toBe(1);
	expect(writes[0]).toEqual({
		method: 'POST',
		path: '/api/dns/blocking',
		body: { blocking: false, timer: 300 }
	});
	await expect(page.getByRole('dialog')).toHaveCount(0);
	// The card shows the new state from the action's result.
	await expect(view.getByRole('meter')).toHaveAccessibleName('Blocking off');

	const resume = view.getByRole('button', { name: 'Resume blocking' });
	await expect(resume).toHaveAttribute('aria-disabled', 'false', { timeout: 3000 });
	await resume.click();
	await expect.poll(() => writes.length).toBe(2);
	expect(writes[1].body).toEqual({ blocking: true, timer: null });
});

test('with the connection switch off there are no controls and nothing is sent', async ({
	page,
	request
}) => {
	reset();
	await seedBoard(request, false);
	await signIn(page);
	await page.goto('/');
	const view = page.locator('[data-view="gauge"]').first();
	await expect(view.getByTestId('gauge')).toHaveCount(1);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/dBlocked/action', {
		data: { target: 'blocking', action: 'pause5m' }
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
	const view = page.locator('[data-view="gauge"]').first();
	await expect(view.getByTestId('gauge')).toHaveCount(1);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/dBlocked/action', {
		data: { target: 'blocking', action: 'pauseIndef' }
	});
	expect(res.status()).toBe(403);
	expect(await res.json()).toEqual({ error: 'login_required' });
	expect(writes).toEqual([]);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the buttons follow the language', async ({ page, request }) => {
		reset();
		await seedBoard(request, true);
		await signIn(page);
		await page.goto('/');
		const view = page.locator('[data-view="gauge"]').first();
		await expect(view.getByTestId('gauge-action')).toHaveText([
			'Pausar 5 min',
			'Pausar 30 min',
			'Pausar hasta reanudar',
			'Reanudar bloqueo'
		]);
	});
});
