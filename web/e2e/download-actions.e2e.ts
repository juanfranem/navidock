import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext } from '@playwright/test';
import { allowAllActions, expect, seed, SCHEMA_VERSION, test } from './helpers';

// Pausing and resuming downloads (M17b, ADR 0073), against the real server and
// a local fake SABnzbd this file starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '0123456789abcdef0123456789abcdef';
const USER = 'admin';
const PASSWORD = 'password1';

type Slot = { nzo_id: string; filename: string; status: string };
let sab: http.Server;
let base: string;
let slots: Slot[] = [];
let queuePaused = false;
/** Every write the fake received, as its query string. */
let writes: Record<string, string>[] = [];

/** The parameters of a write, without the API key. */
const written = (q: URLSearchParams) => {
	const out = Object.fromEntries(q);
	delete out.apikey;
	return out;
};

function reset() {
	slots = [
		{ nzo_id: 'SABnzbd_nzo_a1', filename: 'Harbor.Lights.S02', status: 'Downloading' },
		{ nzo_id: 'SABnzbd_nzo_b2', filename: 'Night.Ferry', status: 'Paused' }
	];
	queuePaused = false;
	writes = [];
}

test.beforeAll(async () => {
	sab = http.createServer((req, res) => {
		const url = new URL(req.url ?? '', 'http://x');
		const q = url.searchParams;
		res.writeHead(200, { 'Content-Type': 'application/json' });
		if (q.get('apikey') !== KEY) {
			res.end(JSON.stringify({ status: false, error: 'API Key Incorrect' }));
			return;
		}
		const mode = q.get('mode');
		if (mode === 'pause' || mode === 'resume') {
			writes.push(written(q));
			queuePaused = mode === 'pause';
			res.end(JSON.stringify({ status: true }));
			return;
		}
		if (mode === 'queue' && q.get('name')) {
			writes.push(written(q));
			const slot = slots.find((s) => s.nzo_id === q.get('value'));
			if (slot) slot.status = q.get('name') === 'pause' ? 'Paused' : 'Downloading';
			res.end(JSON.stringify({ status: true, nzo_ids: [q.get('value')] }));
			return;
		}
		res.end(
			JSON.stringify({
				queue: {
					paused: queuePaused,
					kbpersec: '100',
					slots: slots.map((s) => ({
						...s,
						percentage: '42',
						timeleft: '0:10:00'
					}))
				}
			})
		);
	});
	await new Promise<void>((resolve) => sab.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(sab.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => sab.close(() => resolve()));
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

/** A board with the SABnzbd card and the merged queue card; the switch is as asked. */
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
					id: 'cSab',
					integration: 'sabnzbd',
					name: 'SAB',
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
							id: 'sDl',
							title: 'Downloads',
							span: 2,
							cards: [
								{ id: 'dSab', type: 'sabnzbd.queue', w: 2, h: 3, options: { connection: 'cSab' } },
								{ id: 'dAll', type: 'downloads.queue', w: 2, h: 3, options: { sabnzbd: 'cSab' } }
							]
						}
					]
				}
			]
		})
	);
	const res = await request.put('/api/connections/cSab/secret', { data: { value: KEY } });
	expect(res.status()).toBe(200);
}

test('a signed-in user pauses and resumes downloads, the merged card has no buttons', async ({
	page,
	request
}) => {
	reset();
	await seedBoard(request, true);
	await setLogin(page.request, true);
	const login = await page.request.post('/api/auth/login', {
		data: { username: USER, password: PASSWORD }
	});
	expect(login.ok()).toBe(true);
	await page.goto('/');

	const view = page.locator('[data-view="progress"]').first();
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(2);
	// An active row offers Pause, a paused one Resume; the queue has both.
	await expect(rows.nth(0).getByRole('button')).toHaveText(['Pause']);
	await expect(rows.nth(1).getByRole('button')).toHaveText(['Resume']);
	await expect(view.getByRole('button', { name: 'Pause all' })).toBeVisible();
	await expect(view.getByRole('button', { name: 'Resume all' })).toBeVisible();
	// The merged card shows the rows but never a control.
	const merged = page.locator('[data-view="progress"]').nth(1);
	await expect(merged.getByRole('listitem')).toHaveCount(2);
	await expect(merged.getByRole('button')).toHaveCount(0);

	// Pausing needs no confirmation and sends one request.
	await rows.nth(0).getByRole('button', { name: 'Pause Harbor.Lights.S02' }).click();
	await expect(rows.nth(0).getByRole('button')).toHaveText(['Resume']);
	expect(writes).toEqual([
		{ mode: 'queue', output: 'json', name: 'pause', value: 'SABnzbd_nzo_a1' }
	]);
	await expect(page.getByRole('dialog')).toHaveCount(0);

	// The whole queue, once the cool-down is over.
	const all = view.getByRole('button', { name: 'Pause all' });
	await expect(all).toHaveAttribute('aria-disabled', 'false', { timeout: 3000 });
	await all.click();
	await expect.poll(() => writes.length).toBe(2);
	expect(writes[1]).toEqual({ mode: 'pause', output: 'json' });
	// A paused queue has no row actions, only the queue's.
	await expect(rows.nth(0).getByRole('button')).toHaveCount(0);
	await expect(view.getByRole('button', { name: 'Resume all' })).toBeVisible();
});

test('with the connection switch off there are no controls and nothing is sent', async ({
	page,
	request
}) => {
	reset();
	await seedBoard(request, false);
	await setLogin(page.request, true);
	await page.request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
	await page.goto('/');
	const view = page.locator('[data-view="progress"]').first();
	await expect(view.getByRole('listitem')).toHaveCount(2);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/dSab/action', {
		data: { target: 'SABnzbd_nzo_a1', action: 'pause' }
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
	const view = page.locator('[data-view="progress"]').first();
	await expect(view.getByRole('listitem')).toHaveCount(2);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/dSab/action', {
		data: { target: 'queue', action: 'pauseAll' }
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
		await setLogin(page.request, true);
		await page.request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		await page.goto('/');
		const view = page.locator('[data-view="progress"]').first();
		const rows = view.getByRole('listitem');
		await expect(rows.nth(0).getByRole('button')).toHaveText(['Pausar']);
		await expect(rows.nth(1).getByRole('button')).toHaveText(['Reanudar']);
		await expect(view.getByRole('button', { name: 'Pausar todo' })).toBeVisible();
		await expect(view.getByRole('button', { name: 'Reanudar todo' })).toBeVisible();
	});
});
